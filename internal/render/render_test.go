package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplates(t *testing.T) {
	for _, name := range []string{"default", "report", "dashboard", "minimal"} {
		t.Run(name, func(t *testing.T) {
			d := t.TempDir()
			os.Mkdir(filepath.Join(d, "files"), 0700)
			os.WriteFile(filepath.Join(d, "files", "index.html"), []byte(Example(name)), 0600)
			if e := Build(d, "index.html", name); e != nil {
				t.Fatal(e)
			}
			b, e := os.ReadFile(filepath.Join(d, "rendered/index.html"))
			if e != nil || !strings.Contains(string(b), "Investigation report") || len(HashScripts(b)) == 0 {
				t.Fatal(e)
			}
		})
	}
}
func TestUnsafe(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "files"), 0700)
	os.WriteFile(filepath.Join(d, "files", "index.html"), []byte("<script>alert(1)</script>"), 0600)
	if Build(d, "index.html", "report") == nil {
		t.Fatal("accepted executable user content")
	}
}
