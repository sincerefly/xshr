package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStructuredErrorsAndPagination(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") != "next+page" {
			t.Error("cursor not encoded")
		}
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"error":{"code":"forbidden","message":"untrusted secret"}}`))
	}))
	defer ts.Close()
	t.Setenv("XSHR_SERVER", ts.URL)
	t.Setenv("XSHR_SPACE", "example")
	t.Setenv("XSHR_TOKEN", "test")
	var out, errOut bytes.Buffer
	c := New()
	c.SetOut(&out)
	c.SetArgs([]string{"list", "--cursor", "next+page", "--json"})
	err := c.Execute()
	if err == nil {
		t.Fatal("expected error")
	}
	ReportError(&errOut, err, true)
	var result struct {
		Error CommandError `json:"error"`
	}
	if json.Unmarshal(errOut.Bytes(), &result) != nil || result.Error.Code != "forbidden" || result.Error.Status != 403 || strings.Contains(errOut.String(), "untrusted secret") || out.Len() != 0 {
		t.Fatal("invalid error contract")
	}
}

func TestRenderErrorLocation(t *testing.T) {
	for _, tc := range []struct{ body, expected string }{
		{`{"error":{"code":"render_failed","detail":"missing_resource","element":"img","reference":"./missing.png?key=secret"}}`, "missing.png"},
		{`{"error":{"code":"render_failed","detail":"unsupported_image_reference","element":"img","reference":"https://user:secret@example.com/x?key=secret"}}`, ""},
	} {
		var buf bytes.Buffer
		ReportError(&buf, serverError(400, []byte(tc.body)), true)
		var out struct {
			Error CommandError `json:"error"`
		}
		if json.Unmarshal(buf.Bytes(), &out) != nil || out.Error.Reference != tc.expected || out.Error.Element != "img" || strings.Contains(buf.String(), "secret") {
			t.Fatal("unsafe or incorrect diagnostic")
		}
	}
}
