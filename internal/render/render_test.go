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

func TestLinkRegression(t *testing.T) {
	d := t.TempDir()
	root := filepath.Join(d, "files")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	// Minimal PNG; renderer inlines bytes without decoding.
	if err := os.WriteFile(filepath.Join(root, "p.png"), []byte("png fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, source, want string }{
		{"bare domain", "visit www.example.com", "http://www.example.com"},
		{"http", "[x](http://example.com)", "http://example.com"},
		{"https", "[x](https://example.com)", "https://example.com"},
		{"mail", "[x](mailto:hi@example.com)", "mailto:hi@example.com"},
		{"relative", "[x](./b.md)", "b.md"},
		{"fragment", "[x](b.md#sec)", "b.md#sec"},
		{"relative fragment", "[x](./b.md#sec)", "b.md#sec"},
		{"same page", "[x](#sec)", "#sec"},
		{"parent", "[x](../b.md)", ""},
		{"nested parent", "[x](dir/../b.md)", ""},
		{"telephone", "[x](tel:123)", ""},
		{"javascript", "[x](javascript:alert%281%29)", ""},
		{"encoded traversal", "[x](%2e%2e/b.md)", ""},
		{"network path", "[x](//example.com/b.md)", ""},
		{"query", "[x](b.md?key=secret)", ""},
		{"root relative", "[x](/b.md)", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(root, "index.md"), []byte("# Link test\n\n"+tc.source+"\n\n![local](./p.png)"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Build(d, "index.md", "default"); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(d, "rendered/index.md"))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := html.Parse(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			var anchor, img *html.Node
			var walk func(*html.Node)
			walk = func(n *html.Node) {
				if n.Type == html.ElementNode && n.Data == "a" {
					anchor = n
				}
				if n.Type == html.ElementNode && n.Data == "img" {
					img = n
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
			}
			walk(doc)
			if anchor == nil || anchor.FirstChild == nil || getAttr(anchor, "href") != tc.want {
				t.Fatalf("unexpected anchor: %v; want %q", anchor, tc.want)
			}
			if tc.want == "" {
				for _, a := range anchor.Attr {
					if a.Key == "href" {
						t.Fatal("unsafe href was not removed")
					}
				}
			}
			if img == nil || !strings.HasPrefix(getAttr(img, "src"), "data:image/png;base64,") {
				t.Fatal("relative image missing")
			}
			if externalLink(tc.want) && (getAttr(anchor, "target") != "_blank" || getAttr(anchor, "rel") != "noopener noreferrer") {
				t.Fatal("external link isolation")
			}
		})
	}
	// Managed HTML follows exactly the same link policy, including schemes
	// that Goldmark itself would otherwise strip.
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(`<a href="javascript:alert(1)">safe text</a><a href="./ /escape">unsafe</a><a href="./b.md#sec">valid</a>`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Build(d, "index.html", "report"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(d, "rendered/index.html"))
	if err != nil || !strings.Contains(string(b), "<a>safe text</a>") || !strings.Contains(string(b), "<a>unsafe</a>") || !strings.Contains(string(b), `href="b.md#sec"`) {
		t.Fatal("unsafe HTML href handling")
	}
}

func TestImageErrorLocation(t *testing.T) {
	d := t.TempDir()
	root := filepath.Join(d, "files")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ src, code, ref string }{
		{"./missing.png", "missing_resource", "missing.png"},
		{"https://user:secret@example.com/a.png?key=secret", "unsupported_image_reference", ""},
		{"../outside.png", "unsupported_image_reference", ""},
		{"p.png?key=secret", "unsupported_image_reference", "p.png"},
		{"", "unsupported_image_reference", ""},
	} {
		if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(`<img src="`+tc.src+`">`), 0600); err != nil {
			t.Fatal(err)
		}
		err := Build(d, "index.html", "report")
		element, ref := ErrorLocation(err)
		if ErrorCode(err) != tc.code || element != "img" || ref != tc.ref {
			t.Fatalf("unexpected image diagnosis: %s %s %s", ErrorCode(err), element, ref)
		}
	}
}
