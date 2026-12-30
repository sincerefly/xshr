package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"xshr/internal/config"
	"xshr/internal/share"
	"xshr/internal/store"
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
