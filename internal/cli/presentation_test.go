package cli

import (
	"bytes"
	"encoding/json"
	"github.com/sincerefly/xshr/internal/share"
	"os"
	"path/filepath"
	"testing"
)

func TestPresentationDryRun(t *testing.T) {
	d := t.TempDir()
	layout := filepath.Join(d, "layout.html")
	style := filepath.Join(d, "style.css")
	for p, v := range map[string]string{filepath.Join(d, "index.md"): "# Test", layout: "<main><!-- xshr:content --></main>", style: "body{color:red}"} {
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	var b bytes.Buffer
	c := New()
	c.SetOut(&b)
	c.SetArgs([]string{"publish", d, "--template-file", layout, "--style-file", style, "--dry-run", "--json"})
	if e := c.Execute(); e != nil {
		t.Fatal(e)
	}
	var m share.Manifest
	if e := json.Unmarshal(b.Bytes(), &m); e != nil {
		t.Fatal(e)
	}
	if len(m.Files) != 1 || m.Files[0].Path != "index.md" || m.TemplateFile == nil || m.StyleFile == nil {
		t.Fatalf("private resources not separated: %+v", m)
	}
}
