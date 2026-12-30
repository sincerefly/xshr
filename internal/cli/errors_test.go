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
