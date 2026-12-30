package render

import (
	"bytes"
	"golang.org/x/net/html"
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
			hashes, e := BuildAllWithHashes(d, "index.html", name, "auto")
			if e != nil {
				t.Fatal(e)
			}
			b, e := os.ReadFile(filepath.Join(d, "rendered/index.html"))
			if e != nil || !strings.Contains(string(b), "Investigation report") || len(hashes) == 0 {
				t.Fatal(e)
			}
			assertScriptHashes(t, b, hashes)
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
func TestStandaloneResources(t *testing.T) {
	d := t.TempDir()
	root := filepath.Join(d, "files")
	os.Mkdir(root, 0700)
	os.WriteFile(filepath.Join(root, "index.html"), []byte("<link rel=\"stylesheet\" href=\"style.css\"><script src=\"app.js\"></script>"), 0600)
	os.WriteFile(filepath.Join(root, "style.css"), []byte("body{color:red}"), 0600)
	os.WriteFile(filepath.Join(root, "app.js"), []byte("console.log(1)"), 0600)
	if e := BuildAll(d, "index.html", "none"); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(d, "rendered/index.html"))
	if e != nil || !strings.Contains(string(b), "console.log(1)") || !strings.Contains(string(b), "body{color:red}") {
		t.Fatal(e)
	}
}

func TestIndependentPresentation(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "files"), 0700)
	os.WriteFile(filepath.Join(d, "files", "index.md"), []byte("# Shared content"), 0600)
	for _, layout := range []string{"default", "report", "dashboard", "minimal"} {
		for _, style := range []string{"auto", "light", "dark", "nord", "none"} {
			if e := BuildPresentation(d, "index.md", layout, style); e != nil {
				t.Fatalf("%s/%s: %v", layout, style, e)
			}
			b, e := os.ReadFile(filepath.Join(d, "rendered", "index.md"))
			if e != nil {
				t.Fatal(e)
			}
			if !strings.Contains(string(b), "template-"+layout+" style-"+style) || !strings.Contains(string(b), "<h1>Shared content</h1>") {
				t.Fatalf("incorrect %s/%s", layout, style)
			}
			if (style == "none") != (!strings.Contains(string(b), "<style>")) {
				t.Fatal("unexpected CSS")
			}
		}
	}
}
func TestCustomPresentation(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "files"), 0700)
	os.MkdirAll(filepath.Join(d, "presentation"), 0700)
	os.WriteFile(filepath.Join(d, "files", "index.md"), []byte("# Body content"), 0600)
	layout := filepath.Join(d, "presentation", "template.html")
	css := filepath.Join(d, "presentation", "style.css")
	os.WriteFile(layout, []byte("<main><header>Custom header</header><article><!-- xshr:content --></article></main>"), 0600)
	os.WriteFile(css, []byte(":root{--accent:#abcdef}"), 0600)
	if e := BuildPresentation(d, "index.md", "custom", "custom"); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(d, "rendered", "index.md"))
	if !strings.Contains(string(b), "Custom header") || !strings.Contains(string(b), "#abcdef") || !strings.Contains(string(b), "Body content") {
		t.Fatal("missing custom presentation")
	}
	tv, sv, e := Versions(d, "custom", "custom")
	if e != nil || !strings.HasPrefix(tv, "sha256:") || !strings.HasPrefix(sv, "sha256:") || sv == tv {
		t.Fatal(tv, sv, e)
	}
	for _, bad := range []string{"<main>no slot</main>", "<main><!-- xshr:content --><!-- xshr:content --></main>", "<main><script>alert(1)</script><!-- xshr:content --></main>", "<main><pre><!-- xshr:content --></pre></main>"} {
		os.WriteFile(layout, []byte(bad), 0600)
		if e := BuildPresentation(d, "index.md", "custom", "custom"); e == nil {
			t.Fatal("accepted invalid layout")
		}
	}
	os.WriteFile(layout, []byte("<main><!-- xshr:content --></main>"), 0600)
	for _, bad := range []string{"</STYLE><script>alert(1)</script>", "@import 'https://example.com/a.css';", "body{background:url(https://example.com/a.png)}"} {
		os.WriteFile(css, []byte(bad), 0600)
		if e := BuildPresentation(d, "index.md", "custom", "custom"); e == nil {
			t.Fatal("accepted invalid style")
		}
	}
}

func assertScriptHashes(t *testing.T, b []byte, hashes []string) {
	t.Helper()
	doc, e := html.Parse(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	var actual []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" && n.FirstChild != nil {
			actual = append(actual, scriptHash(n.FirstChild.Data))
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if strings.Join(actual, " ") != strings.Join(hashes, " ") {
		t.Fatal("script bytes differ from trusted hashes")
	}
}
func TestMarkdownRendering(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "files"), 0700)
	p := filepath.Join(d, "files", "index.md")
	os.WriteFile(p, []byte("# My & title\n\n[ext](https://example.com) [mail](mailto:hi@example.com)\n\n- [x] done\n- [ ] todo\n\n```go\npackage main\n```\n\n```mermaid\ngraph TD; A-->B\n```"), 0600)
	hashes, e := BuildAllWithHashes(d, "index.md", "default", "auto")
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(d, "rendered/index.md"))
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"<title>My &amp; title</title>", `href="https://example.com"`, `href="mailto:hi@example.com"`, `rel="noopener noreferrer"`, `type="checkbox"`, `disabled=""`, ".hljs-keyword"} {
		if !strings.Contains(string(b), v) {
			t.Fatalf("missing %s", v)
		}
	}
	assertScriptHashes(t, b, hashes)
	injected := scriptHash("untrusted code")
	for _, h := range AllowedScriptHashes(nil) {
		if h == injected {
			t.Fatal("untrusted script allowed")
		}
	}
	os.WriteFile(p, []byte("![remote](https://example.com/image.png)"), 0600)
	if e = Build(d, "index.md", "default"); ErrorCode(e) != "unsupported_image_reference" {
		t.Fatal(e)
	}
	os.WriteFile(p, []byte("![missing](missing.png)"), 0600)
	if e = Build(d, "index.md", "default"); ErrorCode(e) != "missing_resource" {
		t.Fatal(e)
	}
}
