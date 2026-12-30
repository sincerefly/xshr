package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/sincerefly/xshr/internal/config"
	"github.com/sincerefly/xshr/internal/render"
	"github.com/sincerefly/xshr/internal/share"
	"github.com/sincerefly/xshr/internal/store"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	C       config.Server
	S       *store.Store
	uploads chan struct{}
	limiter *failureLimiter
}

type requestIDKey struct{}

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func New(c config.Server, s *store.Store) http.Handler {
	h := &Server{C: c, S: s, uploads: make(chan struct{}, c.MaxConcurrent), limiter: newFailureLimiter(c.TrustedProxies)}
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Generate a local ID; do not log arbitrary client-provided values.
			r.Header.Del(middleware.RequestIDHeader)
			ctx := context.WithValue(r.Context(), requestIDKey{}, share.Random(16))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			source := h.limiter.source(r)
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				status := ww.Status()
				slog.Info("HTTP", "request_id", requestID(r.Context()), "method", r.Method, "status", status, "bytes", ww.BytesWritten(), "elapsed_ms", time.Since(start).Milliseconds())
				if status == 401 || status == 403 || status == 404 {
					h.limiter.record(source, time.Now())
				}
			}()
			if r.URL.Path != "/healthz" && r.URL.Path != "/readyz" && h.limiter.blocked(source, start) {
				ww.Header().Set("Retry-After", "60")
				ww.Header().Set("Cache-Control", "no-store")
				fail(ww, r, 429, "rate_limited")
				return
			}
			next.ServeHTTP(ww, r)
		})
	})
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					// Panic text and filesystem paths can contain credentials.
					slog.Error("request panic", "request_id", requestID(r.Context()), "panic_type", fmt.Sprintf("%T", recovered), "stack", string(debug.Stack()))
					fail(w, r, 500, "operation_failed")
				}
			}()
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			if strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%5c") {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]string{"status": "ok"}) })
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if h.S.Ready() != nil {
			write(w, 503, map[string]any{"status": "unavailable", "publish_ready": false})
			return
		}
		write(w, 200, map[string]any{"status": "ready", "publish_ready": h.S.Free(h.C.MinFree) == nil})
	})
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/gc", h.gc)
		r.Route("/spaces/{space}", func(r chi.Router) {
			r.Use(h.auth)
			r.Get("/check", h.check)
			r.Get("/shares", h.list)
			r.Post("/shares", h.upload)
			r.Get("/shares/{id}", h.info)
			r.Put("/shares/{id}", h.upload)
			r.Delete("/shares/{id}", h.del)
			r.Post("/shares/{id}/rotate", h.rotate)
		})
	})
	r.Get("/{space}/{id}/*", h.read)
	r.Head("/{space}/{id}/*", h.read)
	r.Get("/{space}/{id}", h.read)
	r.Head("/{space}/{id}", h.read)
	return r
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, r *http.Request, status int, code string) {
	write(w, status, map[string]any{"error": map[string]string{"code": code, "message": code}, "request_id": requestID(r.Context())})
}
func failRender(w http.ResponseWriter, r *http.Request, e error) {
	slog.Warn("render failed", "request_id", requestID(r.Context()), "detail", render.ErrorCode(e))
	detail := map[string]string{"code": "render_failed", "message": "render_failed", "detail": render.ErrorCode(e)}
	element, ref := render.ErrorLocation(e)
	if element != "" {
		detail["element"] = element
	}
	if ref != "" {
		detail["reference"] = ref
	}
	write(w, 400, map[string]any{"error": detail, "request_id": requestID(r.Context())})
}
func errOut(w http.ResponseWriter, r *http.Request, e error) {
	switch {
	case errors.Is(e, share.ErrNotFound):
		fail(w, r, 404, "not_found")
	case errors.Is(e, share.ErrConflict):
		fail(w, r, 409, "revision_conflict")
	case errors.Is(e, share.ErrCapacity):
		fail(w, r, 507, "insufficient_storage")
	default:
		attrs := []any{"request_id", requestID(r.Context()), "type", fmt.Sprintf("%T", e)}
		var pathErr *os.PathError
		if errors.As(e, &pathErr) {
			attrs = append(attrs, "operation", pathErr.Op, "cause_type", fmt.Sprintf("%T", pathErr.Err))
		}
		slog.Error("operation failed", attrs...)
		fail(w, r, 500, "operation_failed")
	}
}
func bearer(r *http.Request) string {
	v := r.Header.Get("Authorization")
	if strings.HasPrefix(v, "Bearer ") {
		return strings.TrimPrefix(v, "Bearer ")
	}
	return ""
}
func (h *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := bearer(r)
		sp := chi.URLParam(r, "space")
		c, ok := h.C.Spaces[sp]
		if tok == "" {
			fail(w, r, 401, "unauthorized")
			return
		}
		valid := false
		for _, t := range c.Tokens {
			if share.Match(tok, t.Hash) {
				valid = true
			}
		}
		if !ok || !valid {
			fail(w, r, 403, "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}
func key(r *http.Request) store.Key {
	return store.Key{Space: chi.URLParam(r, "space"), ID: chi.URLParam(r, "id")}
}
func (h *Server) result(m share.Meta, secret string) map[string]any {
	b, _ := json.Marshal(m.Public())
	var out map[string]any
	json.Unmarshal(b, &out)
	if secret != "" {
		out["url"] = h.C.PublicURL + "/" + m.Space + "/" + m.ID + "/?key=" + url.QueryEscape(secret)
	}
	return out
}
func (h *Server) check(w http.ResponseWriter, r *http.Request) {
	write(w, 200, map[string]any{"status": "ok", "templates": render.Definitions(), "styles": render.Styles(), "max_upload_bytes": h.C.MaxUpload, "max_files": h.C.MaxFiles, "max_presentation_bytes": share.MaxPresentationBytes, "publish_ready": h.S.Ready() == nil && h.S.Free(h.C.MinFree) == nil})
}
func (h *Server) list(w http.ResponseWriter, r *http.Request) {
	ms := h.S.List(key(r).Space, false)
	sort.Slice(ms, func(i, j int) bool {
		if ms[i].Created.Equal(ms[j].Created) {
			return ms[i].ID > ms[j].ID
		}
		return ms[i].Created.After(ms[j].Created)
	})
	cursor := r.URL.Query().Get("cursor")
	if cursor != "" {
		found := false
		for i, m := range ms {
			if m.ID == cursor {
				ms = ms[i+1:]
				found = true
				break
			}
		}
		if !found {
			fail(w, r, 400, "invalid_cursor")
			return
		}
	}
	next := ""
	if len(ms) > 50 {
		next = ms[49].ID
		ms = ms[:50]
	}
	for i := range ms {
		ms[i] = ms[i].Public()
	}
	write(w, 200, map[string]any{"items": ms, "next_cursor": next})
}
func (h *Server) info(w http.ResponseWriter, r *http.Request) {
	m, e := h.S.Info(key(r))
	if e != nil {
		errOut(w, r, e)
		return
	}
	w.Header().Set("ETag", strconv.Quote(m.Revision))
	write(w, 200, m.Public())
}
func (h *Server) del(w http.ResponseWriter, r *http.Request) {
	if e := h.S.Delete(key(r)); e != nil {
		errOut(w, r, e)
		return
	}
	w.WriteHeader(204)
}
func (h *Server) rotate(w http.ResponseWriter, r *http.Request) {
	m, s, e := h.S.Rotate(key(r))
	if e != nil {
		errOut(w, r, e)
		return
	}
	write(w, 200, h.result(m, s))
}
func (h *Server) gc(w http.ResponseWriter, r *http.Request) {
	if h.C.AdminHash == "" || !share.Match(bearer(r), h.C.AdminHash) {
		fail(w, r, 403, "forbidden")
		return
	}
	write(w, 200, h.S.GC(r.URL.Query().Get("dry_run") == "true"))
}
func (h *Server) upload(w http.ResponseWriter, r *http.Request) {
	k := key(r)
	expected := ""
	var old share.Meta
	if r.Method == "PUT" {
		expected = strings.Trim(r.Header.Get("If-Match"), "\"")
		if expected == "" {
			fail(w, r, 428, "revision_required")
			return
		}
		var e error
		old, e = h.S.Info(k)
		if e != nil {
			errOut(w, r, e)
			return
		}
		if old.Revision != expected {
			errOut(w, r, share.ErrConflict)
			return
		}
	} else {
		k.ID = share.Random(16)
	}
	select {
	case h.uploads <- struct{}{}:
		defer func() { <-h.uploads }()
	default:
		fail(w, r, 429, "upload_busy")
		return
	}
	if e := h.S.Free(h.C.MinFree); e != nil {
		errOut(w, r, e)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.C.MaxUpload+(2<<20))
	mr, e := r.MultipartReader()
	if e != nil {
		fail(w, r, 400, "invalid_multipart")
		return
	}
	p, e := mr.NextPart()
	if e != nil || p.FormName() != "manifest" {
		fail(w, r, 400, "missing_manifest")
		return
	}
	b, e := io.ReadAll(io.LimitReader(p, 1<<20+1))
	if e != nil || len(b) > 1<<20 {
		fail(w, r, 413, "manifest_limit")
		return
	}
	var man share.Manifest
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if d.Decode(&man) != nil || d.Decode(&struct{}{}) != io.EOF {
		fail(w, r, 400, "invalid_manifest")
		return
	}
	var declared int64
	for _, f := range man.Files {
		if f.Size > h.C.MaxUpload-declared {
			fail(w, r, 413, "upload_limit")
			return
		}
		if f.Size >= 0 {
			declared += f.Size
		}
	}
	total, e := man.Validate(h.C.MaxUpload, h.C.MaxFiles)
	if e != nil {
		fail(w, r, 400, "invalid_manifest")
		return
	}
	sp := h.C.Spaces[k.Space]
	if man.TTL != "" || expected == "" {
		if _, e = share.Expiry(h.S.Now(), man.TTL, sp.DefaultTTL, sp.MaxTTL, sp.AllowPermanent); e != nil {
			fail(w, r, 400, "invalid_ttl")
			return
		}
	}
	if man.TemplateFile != nil {
		man.Template = "custom"
	}
	if man.StyleFile != nil {
		man.Style = "custom"
	}
	inheritTemplate := expected != "" && man.Template == ""
	inheritStyle := expected != "" && man.Style == ""
	if inheritTemplate {
		man.Template = old.Template
	}
	if inheritStyle {
		man.Style = old.Style
	}
	// Explicit styles imply a managed layout when creating an HTML fragment.
	if expected == "" && man.Template == "" && man.Style != "" && man.Style != "none" {
		man.Template = "default"
	}
	name := render.Name(man.Entry, man.Template)
	style := man.Style
	if style == "" || (inheritStyle && name == "none") || (inheritStyle && old.Template == "none" && name != "none") {
		style = render.DefaultStyle(name)
	}
	if _, ok := render.Lookup(name); !ok && name != "custom" {
		fail(w, r, 400, "invalid_template")
		return
	}
	if _, ok := render.LookupStyle(style); !ok && style != "custom" {
		fail(w, r, 400, "invalid_style")
		return
	}
	if name == "none" && style != "none" {
		fail(w, r, 400, "standalone_requires_style_none")
		return
	}
	if name == "custom" && man.TemplateFile == nil && !inheritTemplate || style == "custom" && man.StyleFile == nil && !inheritStyle {
		fail(w, r, 400, "missing_presentation_file")
		return
	}
	stage, cleanup, e := h.S.Stage()
	if e != nil {
		errOut(w, r, e)
		return
	}
	defer cleanup()
	for _, f := range man.Files {
		p, e = mr.NextPart()
		if e != nil || p.FormName() != f.Part {
			fail(w, r, 400, "unexpected_part")
			return
		}
		if e = store.WriteFile(filepath.Join(stage, "files", f.Path), p, f.Size); e != nil {
			fail(w, r, 400, "invalid_file")
			return
		}
	}
	count := len(man.Files)
	for _, resource := range []struct {
		name    string
		file    *share.PresentationFile
		inherit bool
	}{
		{"template.html", man.TemplateFile, name == "custom" && inheritTemplate},
		{"style.css", man.StyleFile, style == "custom" && inheritStyle},
	} {
		if resource.file != nil {
			p, e = mr.NextPart()
			if e != nil || p.FormName() != resource.file.Part {
				fail(w, r, 400, "unexpected_presentation_part")
				return
			}
			if e = store.WriteFile(filepath.Join(stage, "presentation", resource.name), p, resource.file.Size); e != nil {
				fail(w, r, 400, "invalid_presentation_file")
				return
			}
			count++
		} else if resource.inherit {
			n, e := h.S.CopyPresentation(k, expected, resource.name, stage)
			if e != nil {
				errOut(w, r, e)
				return
			}
			total += n
			count++
		}
	}
	if total > h.C.MaxUpload || count > h.C.MaxFiles {
		fail(w, r, 413, "upload_limit")
		return
	}
	if _, e = mr.NextPart(); e != io.EOF {
		fail(w, r, 400, "extra_part")
		return
	}
	hashes, e := render.BuildAllWithHashes(stage, man.Entry, name, style)
	if e != nil {
		failRender(w, r, e)
		return
	}
	tv, sv, e := render.Versions(stage, name, style)
	if e != nil {
		fail(w, r, 400, "invalid_presentation")
		return
	}
	m := share.Meta{Entry: man.Entry, Template: name, TemplateVersion: tv, ScriptHashes: hashes, Style: style, StyleVersion: sv, Count: count, Bytes: total}
	m, secret, e := h.S.Commit(k, stage, expected, m, func(now time.Time, prev *share.Meta) (*time.Time, error) {
		if prev != nil && man.TTL == "" {
			return prev.Expires, nil
		}
		return share.Expiry(now, man.TTL, sp.DefaultTTL, sp.MaxTTL, sp.AllowPermanent)
	})
	if e != nil {
		errOut(w, r, e)
		return
	}
	status := 201
	if expected != "" {
		status = 200
	}
	write(w, status, h.result(m, secret))
}
func (h *Server) sign(m share.Meta, exp int64) string {
	msg := fmt.Sprintf("%s/%s/%d/%d", m.Space, m.ID, m.Generation, exp)
	mac := hmac.New(sha256.New, h.C.Secret)
	mac.Write([]byte(msg))
	return strconv.FormatInt(exp, 10) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (h *Server) cookieOK(r *http.Request, m share.Meta) bool {
	c, e := r.Cookie("xshr_" + m.ID)
	if e != nil {
		return false
	}
	s := strings.Split(c.Value, ".")
	if len(s) != 2 {
		return false
	}
	exp, e := strconv.ParseInt(s[0], 10, 64)
	return e == nil && h.S.Now().Unix() < exp && hmac.Equal([]byte(c.Value), []byte(h.sign(m, exp)))
}
func (h *Server) read(w http.ResponseWriter, r *http.Request) {
	k := key(r)
	if !share.SpaceOK(k.Space) || !share.IDOK(k.ID) {
		http.NotFound(w, r)
		return
	}
	sp, ok := h.C.Spaces[k.Space]
	if !ok {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	vs, explicit := q["key"]
	tok := bearer(r)
	base := "/" + k.Space + "/" + k.ID + "/"
	p := chi.URLParam(r, "*")
	if p != "" && !share.PathOK(p) {
		http.NotFound(w, r)
		return
	}
	auth := func(m share.Meta) bool {
		if explicit {
			return len(vs) == 1 && vs[0] != "" && share.Match(vs[0], m.KeyHash)
		}
		if tok != "" {
			return share.Match(tok, m.KeyHash)
		}
		return h.cookieOK(r, m)
	}
	raw := q.Get("raw") == "1" || tok != ""
	m, f, e := h.S.WithFile(k, auth, func(m share.Meta) (string, bool) {
		name := p
		if name == "" {
			name = m.Entry
		}
		ext := strings.ToLower(path.Ext(name))
		return name, !raw && (name == m.Entry && m.Template != "none" || ext == ".html" || ext == ".htm")
	})
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	if explicit {
		exp := h.S.Now().Add(30 * time.Minute)
		if m.Expires != nil && m.Expires.Before(exp) {
			exp = *m.Expires
		}
		http.SetCookie(w, &http.Cookie{Name: "xshr_" + m.ID, Value: h.sign(m, exp.Unix()), Path: base, Expires: exp, HttpOnly: true, Secure: strings.HasPrefix(h.C.PublicURL, "https:"), SameSite: http.SameSiteLaxMode})
		dest := base + strings.Join(escapePath(p), "/")
		if p == "" && strings.Contains(m.Entry, "/") {
			dest = base + strings.Join(escapePath(m.Entry), "/")
		}
		q.Del("key")
		if len(q) > 0 {
			dest += "?" + q.Encode()
		}
		http.Redirect(w, r, dest, 303)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/") && p == "" {
		http.Redirect(w, r, base, 303)
		return
	}
	if p == "" && strings.Contains(m.Entry, "/") {
		http.Redirect(w, r, base+strings.Join(escapePath(m.Entry), "/"), 303)
		return
	}
	name := p
	if name == "" {
		name = m.Entry
	}
	ext := strings.ToLower(path.Ext(name))
	info, e := f.Stat()
	if e != nil {
		http.NotFound(w, r)
		return
	}
	isRendered := !raw && name == m.Entry && m.Template != "none"
	csp := "sandbox; default-src 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'none'"
	if !raw && (isRendered || ext == ".html" || ext == ".htm") {
		allowed := h.C.PublicURL + base
		script := "'none'"
		sandbox := "sandbox"
		if isRendered {
			hashes := render.AllowedScriptHashes(m.ScriptHashes)
			if len(hashes) > 0 {
				script = strings.Join(hashes, " ")
				sandbox = "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox"
			}
		} else if sp.AllowScripts {
			script = "'unsafe-inline' " + allowed
			sandbox = "sandbox allow-scripts"
		}
		csp = sandbox + "; default-src 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; frame-src 'none'; worker-src 'none'; form-action 'none'; connect-src 'none'; script-src " + script + "; style-src 'unsafe-inline' " + allowed + "; img-src " + allowed + " data:; font-src " + allowed + " data:"
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	} else if raw {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
	} else {
		switch ext {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".css", ".js", ".woff", ".woff2", ".txt", ".md", ".json":
			w.Header().Set("Content-Type", mime.TypeByExtension(ext))
			if ext == ".js" {
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			}
		case ".pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", "attachment")
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment")
		}
	}
	w.Header().Set("Content-Security-Policy", csp)
	http.ServeContent(w, r, name, info.ModTime(), f)
}
func escapePath(s string) []string {
	a := strings.Split(s, "/")
	for i := range a {
		a[i] = url.PathEscape(a[i])
	}
	return a
}
