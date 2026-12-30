package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"github.com/sincerefly/xshr/internal/config"
	"github.com/sincerefly/xshr/internal/share"
	"github.com/sincerefly/xshr/internal/store"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestLifecycle(t *testing.T) {
	dir := t.TempDir()
	s, e := store.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	now := time.Now()
	s.Now = func() time.Time { return now }
	cfg := config.Server{PublicURL: "http://localhost", MaxUpload: 1000000, MaxFiles: 10, MaxConcurrent: 2, Secret: []byte(strings.Repeat("x", 32)), Spaces: map[string]config.Space{"example": {Tokens: []config.Token{{ID: "one", Hash: share.Hash("publisher")}}, DefaultTTL: "7d", MaxTTL: "30d", AllowScripts: true}, "other": {Tokens: []config.Token{{ID: "two", Hash: share.Hash("other")}}, DefaultTTL: "7d", MaxTTL: "30d"}}, AdminHash: share.Hash("admin")}
	h := New(cfg, s)
	call := func(method, p, tok string, body io.Reader, typ, rev string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, p, body)
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		if typ != "" {
			r.Header.Set("Content-Type", typ)
		}
		if rev != "" {
			r.Header.Set("If-Match", rev)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	upload := func(method, p, rev, text string) *httptest.ResponseRecorder {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		f, _ := mw.CreateFormField("manifest")
		json.NewEncoder(f).Encode(share.Manifest{Entry: "index.html", Template: "report", Files: []share.File{{Part: "f0", Path: "index.html", Size: int64(len(text))}, {Part: "f1", Path: "asset.txt", Size: 3}}})
		f, _ = mw.CreateFormFile("f0", "file")
		io.WriteString(f, text)
		f, _ = mw.CreateFormFile("f1", "file")
		io.WriteString(f, "abc")
		mw.Close()
		return call(method, p, "publisher", &b, mw.FormDataContentType(), rev, nil)
	}
	api := "/api/v1/spaces/example/shares"
	bad := upload("POST", api, "", `<img src="missing.png?key=private-value">`)
	if bad.Code != 400 || !strings.Contains(bad.Body.String(), `"element":"img"`) || !strings.Contains(bad.Body.String(), `"reference":"missing.png"`) || strings.Contains(bad.Body.String(), "private-value") {
		t.Fatal("missing or unsafe image diagnostic")
	}
	w := upload("POST", api, "", "<h1>test</h1>")
	if w.Code != 201 {
		t.Fatalf("publish %d %s", w.Code, w.Body)
	}
	var result map[string]any
	json.Unmarshal(w.Body.Bytes(), &result)
	id := result["id"].(string)
	rev := result["revision"].(string)
	u, _ := url.Parse(result["url"].(string))
	base := "/example/" + id + "/"
	req := func(p, tok string, cookie *http.Cookie) *httptest.ResponseRecorder {
		return call("GET", p, tok, nil, "", "", cookie)
	}
	if req(base, "", nil).Code != 404 || req(base+"asset.txt", "", nil).Code != 404 || req("/api/v1/spaces/other/shares", "publisher", nil).Code != 403 {
		t.Fatal("unauthorized read")
	}
	w = req(u.RequestURI(), "", nil)
	if w.Code != 303 || len(w.Result().Cookies()) != 1 {
		t.Fatalf("key %d %s", w.Code, w.Body)
	}
	cookie := w.Result().Cookies()[0]
	w = req(base, "", cookie)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "test") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts") {
		t.Fatalf("view %d %s", w.Code, w.Body)
	}
	if w = req(base+"asset.txt", "", cookie); w.Code != 200 || w.Body.String() != "abc" {
		t.Fatal("asset")
	}
	if req(base+"?key=wrong", "", cookie).Code != 404 {
		t.Fatal("wrong explicit key")
	}
	if w = upload("PUT", api+"/"+id, rev, "<h1>updated</h1>"); w.Code != 200 {
		t.Fatalf("update %d %s", w.Code, w.Body)
	}
	if upload("PUT", api+"/"+id, rev, "<h1>stale</h1>").Code != 409 {
		t.Fatal("conflicting update")
	}
	if !strings.Contains(req(base, "", cookie).Body.String(), "updated") {
		t.Fatal("stable cookie")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = store.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	s.Now = func() time.Time { return now }
	h = New(cfg, s)
	if req(base, "", cookie).Code != 200 {
		t.Fatal("restart")
	}
	w = call("POST", api+"/"+id+"/rotate", "publisher", nil, "", "", nil)
	if w.Code != 200 || req(base, "", cookie).Code != 404 || req(u.RequestURI(), "", nil).Code != 404 {
		t.Fatal("rotate")
	}
	json.Unmarshal(w.Body.Bytes(), &result)
	u, _ = url.Parse(result["url"].(string))
	if req(u.RequestURI(), "", nil).Code != 303 {
		t.Fatal("rotated key")
	}
	now = now.Add(8 * 24 * time.Hour)
	if req(u.RequestURI(), "", nil).Code != 404 {
		t.Fatal("expired")
	}
	if n := s.GC(true); n.Expired != 1 {
		t.Fatal(n)
	}
	if n := s.GC(false); n.Expired != 1 || n.Errors != 0 {
		t.Fatal(n)
	}
}

func TestCustomPresentationLifecycle(t *testing.T) {
	s, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	cfg := config.Server{PublicURL: "http://localhost", MaxUpload: 1000000, MaxFiles: 10, MaxConcurrent: 2, Secret: []byte(strings.Repeat("x", 32)), Spaces: map[string]config.Space{"example": {Tokens: []config.Token{{ID: "one", Hash: share.Hash("publisher")}}, DefaultTTL: "7d", MaxTTL: "30d"}}}
	h := New(cfg, s)
	api := "/api/v1/spaces/example/shares"
	upload := func(method, p, rev, body, template, style, layout, css string) *httptest.ResponseRecorder {
		m := share.Manifest{Entry: "index.md", Template: template, Style: style, Files: []share.File{{Part: "body", Path: "index.md", Size: int64(len(body))}}}
		if layout != "" {
			m.TemplateFile = &share.PresentationFile{Part: "layout", Size: int64(len(layout))}
		}
		if css != "" {
			m.StyleFile = &share.PresentationFile{Part: "style", Size: int64(len(css))}
		}
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		f, _ := mw.CreateFormField("manifest")
		json.NewEncoder(f).Encode(m)
		for _, part := range []struct{ name, value string }{{"body", body}, {"layout", layout}, {"style", css}} {
			if part.value == "" {
				continue
			}
			f, _ = mw.CreateFormFile(part.name, "file")
			io.WriteString(f, part.value)
		}
		mw.Close()
		r := httptest.NewRequest(method, p, &b)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.Header.Set("Authorization", "Bearer publisher")
		r.Header.Set("If-Match", rev)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := upload("POST", api, "", "# First", "", "", "<main><header>External skeleton</header><article><!-- xshr:content --></article></main>", ":root{--accent:#aabbcc}")
	if w.Code != 201 {
		t.Fatalf("create %d %s", w.Code, w.Body)
	}
	var m share.Meta
	var result map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	json.Unmarshal(w.Body.Bytes(), &result)
	if m.Template != "custom" || m.Style != "custom" || m.TemplateVersion == "" || m.StyleVersion == "" {
		t.Fatal("presentation metadata")
	}
	u, _ := url.Parse(result["url"].(string))
	base := "/example/" + m.ID + "/"
	get := func(p string, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", p, nil)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w = get(u.RequestURI(), nil)
	if w.Code != 303 {
		t.Fatal("auth")
	}
	cookie := w.Result().Cookies()[0]
	w = get(base, cookie)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "External skeleton") || !strings.Contains(w.Body.String(), "#aabbcc") {
		t.Fatal("first render")
	}
	if get(base+"presentation/template.html", cookie).Code != 404 {
		t.Fatal("private layout exposed")
	}
	w = upload("PUT", api+"/"+m.ID, m.Revision, "# Updated", "", "", "", "")
	if w.Code != 200 {
		t.Fatalf("update %d %s", w.Code, w.Body)
	}
	var next share.Meta
	json.Unmarshal(w.Body.Bytes(), &next)
	if next.TemplateVersion != m.TemplateVersion || next.StyleVersion != m.StyleVersion {
		t.Fatal("not inherited")
	}
	w = get(base, cookie)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Updated") || !strings.Contains(w.Body.String(), "#aabbcc") {
		t.Fatal("updated render")
	}
	w = upload("PUT", api+"/"+m.ID, next.Revision, "# Builtin", "dashboard", "nord", "", "")
	if w.Code != 200 {
		t.Fatalf("switch %d %s", w.Code, w.Body)
	}
	if w = get(base, cookie); w.Code != 200 || !strings.Contains(w.Body.String(), "layout-dashboard") || !strings.Contains(w.Body.String(), "#88c0d0") {
		t.Fatal("switched render")
	}
}

func TestOpaqueRequestID(t *testing.T) {
	h := New(config.Server{MaxConcurrent: 1}, nil)
	seen := map[string]bool{}
	for i := 0; i < 10; i++ {
		r := httptest.NewRequest("GET", "/api/v1/spaces/example/shares", nil)
		r.Header.Set("X-Request-ID", "client-secret.example.local")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var result struct {
			RequestID string `json:"request_id"`
		}
		if w.Code != 401 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("unexpected response")
		}
		decoded, err := base64.RawURLEncoding.DecodeString(result.RequestID)
		if err != nil || len(decoded) != 16 || seen[result.RequestID] || strings.Contains(w.Body.String(), "client-secret") {
			t.Fatal("request ID is not opaque and unique")
		}
		seen[result.RequestID] = true
	}
}
