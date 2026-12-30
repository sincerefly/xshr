package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sincerefly/xshr/internal/config"
	"github.com/sincerefly/xshr/internal/httpapi"
	"github.com/sincerefly/xshr/internal/render"
	"github.com/sincerefly/xshr/internal/share"
	"github.com/sincerefly/xshr/internal/store"
	"github.com/spf13/cobra"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
)

type clientSpace struct {
	Token    string `yaml:"token"`
	TokenEnv string `yaml:"token_env"`
}
type clientConfig struct {
	Server       string                 `yaml:"server"`
	DefaultSpace string                 `yaml:"default_space"`
	Spaces       map[string]clientSpace `yaml:"spaces"`
}
type opts struct {
	cfg, server, space string
	json, verbose      bool
}
type client struct {
	server, space, token string
	http                 *http.Client
}

func (o *opts) client(c *cobra.Command, admin bool) (client, error) {
	var cc clientConfig
	p := o.cfg
	if p == "" {
		d, e := os.UserConfigDir()
		if e == nil {
			p = filepath.Join(d, "xshr", "config.yaml")
		}
	}
	if p != "" {
		if i, e := os.Stat(p); e == nil {
			if i.Mode().Perm()&0077 != 0 {
				return client{}, &CommandError{Code: "unsafe_config", Message: "Restrict client config permissions to the owner."}
			}
			if e = config.Load(p, &cc); e != nil {
				return client{}, e
			}
		} else if o.cfg != "" || !os.IsNotExist(e) {
			return client{}, e
		}
	}
	srv := cc.Server
	if v := os.Getenv("XSHR_SERVER"); v != "" {
		srv = v
	}
	if o.server != "" {
		srv = o.server
	}
	srv = strings.TrimRight(srv, "/")
	if !config.URLValid(srv) {
		return client{}, &CommandError{Code: "invalid_server", Message: "Set XSHR_SERVER to the HTTPS origin or loopback HTTP URL."}
	}
	sp := cc.DefaultSpace
	if v := os.Getenv("XSHR_SPACE"); v != "" {
		sp = v
	}
	if o.space != "" {
		sp = o.space
	}
	if !admin && !share.SpaceOK(sp) {
		return client{}, &CommandError{Code: "invalid_space", Message: "Set XSHR_SPACE to a valid configured space."}
	}
	tok := os.Getenv("XSHR_TOKEN")
	if admin {
		tok = os.Getenv("XSHR_ADMIN_TOKEN")
	} else if tok == "" {
		if strings.TrimRight(cc.Server, "/") != srv {
			return client{}, &CommandError{Code: "server_changed", Message: "Set the token explicitly for the selected server."}
		}
		s := cc.Spaces[sp]
		if s.Token != "" && s.TokenEnv != "" {
			return client{}, &CommandError{Code: "ambiguous_token", Message: "Configure only token_env or token."}
		}
		tok = s.Token
		if s.TokenEnv != "" {
			tok = os.Getenv(s.TokenEnv)
		}
	}
	if tok == "" {
		return client{}, &CommandError{Code: "missing_token", Message: "Inject XSHR_TOKEN or XSHR_ADMIN_TOKEN using your secret provider."}
	}
	return client{srv, sp, tok, &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c client) endpoint(s string) string { return "/api/v1/spaces/" + c.space + s }
func (c client) request(ctx context.Context, method, path string, body io.Reader, ctype, rev string) (json.RawMessage, error) {
	r, e := http.NewRequestWithContext(ctx, method, c.server+path, body)
	if e != nil {
		return nil, fmt.Errorf("request construction failed")
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	if rev != "" {
		r.Header.Set("If-Match", rev)
	}
	resp, e := c.http.Do(r)
	if e != nil {
		return nil, &CommandError{Code: "request_failed", Message: "Request failed. For a write, check server state before retrying."}
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if e != nil {
		return nil, &CommandError{Code: "response_failed", Message: "Response read failed. For a write, check server state before retrying."}
	}
	if resp.StatusCode >= 300 || resp.StatusCode < 200 {
		return nil, serverError(resp.StatusCode, b)
	}
	if len(b) == 0 {
		return json.RawMessage("{}"), nil
	}
	if !json.Valid(b) {
		return nil, &CommandError{Code: "invalid_response", Message: "Invalid JSON response; check server URL and compatibility."}
	}
	return b, nil
}
func output(c *cobra.Command, o *opts, v any) error {
	enc := json.NewEncoder(c.OutOrStdout())
	enc.SetEscapeHTML(false)
	if !o.json {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(v)
}
func idArgs(c *cobra.Command, a []string) error {
	if len(a) != 1 || !share.IDOK(a[0]) {
		return &CommandError{Code: "invalid_id", Message: "Supply a valid share ID from list or publish."}
	}
	return nil
}

var Version = "dev"
var Commit = "unknown"

func versionInfo() map[string]string {
	v, commit := Version, Commit
	if b, ok := debug.ReadBuildInfo(); ok {
		if v == "dev" && b.Main.Version != "" && b.Main.Version != "(devel)" {
			v = b.Main.Version
		}
		for _, s := range b.Settings {
			if commit == "unknown" && s.Key == "vcs.revision" {
				commit = s.Value
			}
		}
	}
	return map[string]string{"version": v, "commit": commit}
}
func New() *cobra.Command {
	o := &opts{}
	r := &cobra.Command{Use: "xshr", Short: "Self-hosted artifact sharing", SilenceUsage: true, SilenceErrors: true}
	f := r.PersistentFlags()
	f.StringVar(&o.cfg, "config", "", "configuration path")
	f.StringVar(&o.server, "server", "", "server origin")
	f.StringVar(&o.space, "space", "", "space")
	f.BoolVar(&o.json, "json", false, "machine-readable output")
	f.BoolVar(&o.verbose, "verbose", false, "verbose diagnostics")
	r.AddCommand(&cobra.Command{Use: "version", Args: cobra.NoArgs, RunE: func(c *cobra.Command, a []string) error {
		return output(c, o, versionInfo())
	}})
	token := &cobra.Command{Use: "token"}
	token.AddCommand(&cobra.Command{Use: "generate", Args: cobra.NoArgs, RunE: func(c *cobra.Command, a []string) error {
		k := share.Random(32)
		return output(c, o, map[string]string{"token": k, "hash": "sha256:" + share.Hash(k)})
	}})
	r.AddCommand(token)
	templates := &cobra.Command{Use: "template"}
	templates.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(c *cobra.Command, a []string) error { return output(c, o, render.Definitions()) }})
	for _, kind := range []string{"show", "example"} {
		kind := kind
		templates.AddCommand(&cobra.Command{Use: kind + " NAME", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
			d, ok := render.Lookup(a[0])
			if !ok {
				return fmt.Errorf("unknown template")
			}
			if kind == "show" {
				return output(c, o, d)
			}
			v := render.Example(a[0])
			if o.json {
				return output(c, o, map[string]string{"html": v})
			}
			_, e := fmt.Fprintln(c.OutOrStdout(), v)
			return e
		}})
	}
	templates.AddCommand(&cobra.Command{Use: "source NAME", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
		if _, ok := render.Lookup(a[0]); !ok || a[0] == "none" {
			return fmt.Errorf("unknown managed template")
		}
		v, e := render.TemplateSource(a[0])
		if e != nil {
			return e
		}
		if o.json {
			return output(c, o, map[string]string{"html": v})
		}
		_, e = fmt.Fprint(c.OutOrStdout(), v)
		return e
	}})
	r.AddCommand(templates)
	styles := &cobra.Command{Use: "style"}
	styles.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(c *cobra.Command, a []string) error { return output(c, o, render.Styles()) }})
	styles.AddCommand(&cobra.Command{Use: "show NAME", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
		d, ok := render.LookupStyle(a[0])
		if !ok {
			return fmt.Errorf("unknown style")
		}
		v, e := render.StyleSource(a[0])
		if e != nil {
			return e
		}
		return output(c, o, map[string]any{"definition": d, "css": v})
	}})
	styles.AddCommand(&cobra.Command{Use: "example NAME", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
		if _, ok := render.LookupStyle(a[0]); !ok {
			return fmt.Errorf("unknown style")
		}
		v, e := render.StyleSource(a[0])
		if e != nil {
			return e
		}
		if o.json {
			return output(c, o, map[string]string{"css": v})
		}
		_, e = fmt.Fprint(c.OutOrStdout(), v)
		return e
	}})
	r.AddCommand(styles)
	r.AddCommand(&cobra.Command{Use: "serve", Args: cobra.NoArgs, RunE: func(c *cobra.Command, a []string) error {
		p := o.cfg
		if p == "" {
			p = "server.yaml"
		}
		cfg, e := config.LoadServer(p)
		if e != nil {
			return e
		}
		s, e := store.Open(cfg.DataDir)
		if e != nil {
			return e
		}
		defer s.Close()
		slog.Info("startup GC", "result", s.GC(false))
		ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		interval, _ := share.Duration(cfg.GCInterval)
		done := make(chan struct{})
		go func() {
			defer close(done)
			t := time.NewTicker(interval)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					slog.Info("GC", "result", s.GC(false))
				}
			}
		}()
		srv := &http.Server{Addr: cfg.Listen, Handler: httpapi.New(cfg, s), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 5 * time.Minute, WriteTimeout: 5 * time.Minute, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
		ch := make(chan error, 1)
		go func() { ch <- srv.ListenAndServe() }()
		select {
		case e = <-ch:
			stop()
			<-done
			if errors.Is(e, http.ErrServerClosed) {
				return nil
			}
			return e
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			e = srv.Shutdown(shutdown)
			if e != nil {
				srv.Close()
			}
			<-done
			return e
		}
	}})
	for _, kind := range []string{"list", "info", "delete", "rotate", "doctor", "gc"} {
		kind := kind
		var dry bool
		var cursor string
		cmd := &cobra.Command{Use: kind, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, a []string) error {
			cl, e := o.client(cmd, kind == "gc")
			if e != nil {
				return e
			}
			method, p := "GET", ""
			switch kind {
			case "list":
				p = cl.endpoint("/shares")
				if cursor != "" {
					p += "?cursor=" + url.QueryEscape(cursor)
				}
			case "info":
				p = cl.endpoint("/shares/" + a[0])
			case "delete":
				method = "DELETE"
				p = cl.endpoint("/shares/" + a[0])
			case "rotate":
				method = "POST"
				p = cl.endpoint("/shares/" + a[0] + "/rotate")
			case "doctor":
				p = cl.endpoint("/check")
			case "gc":
				method = "POST"
				p = "/api/v1/gc"
				if dry {
					p += "?dry_run=true"
				}
			}
			v, e := cl.request(cmd.Context(), method, p, nil, "", "")
			if e != nil {
				return e
			}
			return output(cmd, o, v)
		}}
		if kind == "info" || kind == "delete" || kind == "rotate" {
			cmd.Use += " ID"
			cmd.Args = idArgs
		}
		if kind == "list" {
			cmd.Flags().StringVar(&cursor, "cursor", "", "next page cursor")
		}
		if kind == "gc" {
			cmd.Flags().BoolVar(&dry, "dry-run", false, "report only")
		}
		r.AddCommand(cmd)
	}
	r.AddCommand(uploadCommand(o, false), uploadCommand(o, true))
	return r
}

type uploadFile struct {
	share.File
	local string
}

func collect(src, name, entry string, in io.Reader) ([]uploadFile, string, func(), error) {
	cleanup := func() {}
	if src == "-" {
		if !share.PathOK(name) || strings.Contains(name, "/") {
			return nil, "", cleanup, fmt.Errorf("stdin requires --name")
		}
		f, e := os.CreateTemp("", "xshr-stdin-")
		if e != nil {
			return nil, "", cleanup, e
		}
		cleanup = func() { os.Remove(f.Name()) }
		n, e := io.Copy(f, io.LimitReader(in, 100000001))
		f.Close()
		if e != nil || n > 100000000 {
			cleanup()
			return nil, "", func() {}, fmt.Errorf("stdin limit")
		}
		return []uploadFile{{share.File{Part: "f0", Path: name, Size: n}, f.Name()}}, name, cleanup, nil
	}
	i, e := os.Lstat(src)
	if e != nil {
		return nil, "", cleanup, e
	}
	files := []uploadFile{}
	add := func(file, p string, i os.FileInfo) error {
		if !i.Mode().IsRegular() || !share.PathOK(p) {
			return fmt.Errorf("unsupported path")
		}
		low := strings.ToLower(filepath.Base(p))
		if low == ".env" || strings.HasSuffix(low, ".pem") || strings.HasSuffix(low, ".key") || low == "credentials" || low == "id_rsa" || low == "id_ed25519" {
			return fmt.Errorf("credential-like file rejected")
		}
		files = append(files, uploadFile{share.File{Part: fmt.Sprintf("f%d", len(files)), Path: p, Size: i.Size()}, file})
		return nil
	}
	if i.IsDir() {
		e = filepath.Walk(src, func(p string, i os.FileInfo, e error) error {
			if e != nil {
				return e
			}
			if p == src {
				return nil
			}
			if strings.HasPrefix(i.Name(), ".") {
				if i.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if i.IsDir() {
				return nil
			}
			rel, e := filepath.Rel(src, p)
			if e != nil {
				return e
			}
			return add(p, filepath.ToSlash(rel), i)
		})
		if e != nil {
			return nil, "", cleanup, e
		}
		if entry == "" {
			for _, cand := range []string{"index.html", "index.md"} {
				for _, f := range files {
					if f.Path == cand {
						entry = cand
						break
					}
				}
				if entry != "" {
					break
				}
			}
		}
	} else {
		entry = filepath.Base(src)
		if name != "" {
			entry = name
		}
		e = add(src, entry, i)
		if e != nil {
			return nil, "", cleanup, e
		}
	}
	return files, entry, cleanup, nil
}
func uploadCommand(o *opts, update bool) *cobra.Command {
	var ttl, tmpl, style, templateFile, styleFile, entry, name, revision string
	var dry bool
	use := "publish PATH"
	argc := 1
	if update {
		use = "update ID PATH"
		argc = 2
	}
	cmd := &cobra.Command{Use: use, Args: cobra.ExactArgs(argc), RunE: func(c *cobra.Command, a []string) error {
		if tmpl != "" && templateFile != "" || style != "" && styleFile != "" {
			return fmt.Errorf("choose built-in name or file for each presentation dimension")
		}
		src := a[len(a)-1]
		files, ent, cleanup, e := collect(src, name, entry, c.InOrStdin())
		if e != nil {
			return e
		}
		defer cleanup()
		man := share.Manifest{Entry: ent, TTL: ttl, Template: tmpl, Style: style}
		// Explicit presentation paths are private metadata, even when placed
		// inside the submitted directory. Exclude them from the public tree.
		public := files[:0]
		for _, f := range files {
			private := false
			for _, src := range []string{templateFile, styleFile} {
				if src == "" {
					continue
				}
				a, e := os.Stat(f.local)
				if e != nil {
					return e
				}
				b, e := os.Lstat(src)
				if e != nil {
					return e
				}
				if os.SameFile(a, b) {
					private = true
					break
				}
			}
			if private {
				if f.Path == ent {
					return fmt.Errorf("presentation file cannot be the content entry")
				}
				continue
			}
			public = append(public, f)
		}
		files = public
		for _, f := range files {
			man.Files = append(man.Files, f.File)
		}
		for _, resource := range []struct {
			src, part string
			target    **share.PresentationFile
		}{
			{templateFile, "presentation-template", &man.TemplateFile}, {styleFile, "presentation-style", &man.StyleFile},
		} {
			if resource.src == "" {
				continue
			}
			i, e := os.Lstat(resource.src)
			if e != nil {
				return e
			}
			if !i.Mode().IsRegular() || i.Size() <= 0 || i.Size() > share.MaxPresentationBytes {
				return fmt.Errorf("invalid presentation file")
			}
			*resource.target = &share.PresentationFile{Part: resource.part, Size: i.Size()}
			files = append(files, uploadFile{share.File{Part: resource.part, Size: i.Size()}, resource.src})
		}
		if _, e = man.Validate(1<<40, 100000); e != nil {
			return e
		}
		if dry {
			return output(c, o, man)
		}
		cl, e := o.client(c, false)
		if e != nil {
			return e
		}
		p := cl.endpoint("/shares")
		method := "POST"
		rev := revision
		if update {
			if !share.IDOK(a[0]) {
				return fmt.Errorf("invalid ID")
			}
			p += "/" + a[0]
			method = "PUT"
			if rev == "" {
				b, e := cl.request(c.Context(), "GET", p, nil, "", "")
				if e != nil {
					return e
				}
				var m share.Meta
				if json.Unmarshal(b, &m) != nil || m.Revision == "" {
					return fmt.Errorf("missing revision")
				}
				rev = m.Revision
			}
		}
		pr, pw := io.Pipe()
		defer pr.Close()
		mw := multipart.NewWriter(pw)
		go func() {
			var err error
			defer func() { pw.CloseWithError(err) }()
			var part io.Writer
			part, err = mw.CreateFormField("manifest")
			if err != nil {
				return
			}
			err = json.NewEncoder(part).Encode(man)
			if err != nil {
				return
			}
			for _, f := range files {
				part, err = mw.CreateFormFile(f.Part, "file")
				if err != nil {
					return
				}
				var in *os.File
				in, err = os.Open(f.local)
				if err != nil {
					return
				}
				_, err = io.Copy(part, in)
				in.Close()
				if err != nil {
					return
				}
			}
			err = mw.Close()
		}()
		v, e := cl.request(c.Context(), method, p, pr, mw.FormDataContentType(), rev)
		if e != nil {
			return e
		}
		return output(c, o, v)
	}}
	f := cmd.Flags()
	f.StringVar(&ttl, "ttl", "", "share lifetime")
	f.StringVar(&tmpl, "template", "", "layout template")
	f.StringVar(&style, "style", "", "visual style")
	f.StringVar(&templateFile, "template-file", "", "custom HTML fragment layout containing a content slot")
	f.StringVar(&styleFile, "style-file", "", "custom self-contained CSS")
	f.StringVar(&entry, "entry", "", "entry file")
	f.StringVar(&name, "name", "", "stdin/file name")
	f.StringVar(&revision, "revision", "", "expected revision")
	f.BoolVar(&dry, "dry-run", false, "show publication manifest")
	return cmd
}
