package render

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/sincerefly/xshr/internal/share"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"html/template"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

//go:embed assets/* templates/* styles/*
var assets embed.FS

type Definition struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Components  []string `json:"components"`
}

func Definitions() []Definition {
	out := []Definition{}
	for _, v := range []string{"default", "report", "dashboard", "minimal", "none"} {
		out = append(out, Definition{v, "2", map[string]string{"default": "Readable documents", "report": "Investigation report", "dashboard": "Interactive metrics", "minimal": "Minimal document", "none": "Standalone HTML"}[v], []string{"alert", "badge", "metric", "metrics", "timeline", "card", "compare", "chart", "table[data-sortable]", "input[data-filter]"}})
	}
	return out
}
func Lookup(name string) (Definition, bool) {
	for _, d := range Definitions() {
		if d.Name == name {
			return d, true
		}
	}
	return Definition{}, false
}
func Example(name string) string {
	if name == "none" {
		return "<!doctype html><html><body><button id=\"b\">0</button><script>let n=0;b.onclick=()=>b.textContent=++n</script></body></html>"
	}
	return "<header><h1>Investigation report</h1></header><p class=\"alert\">Example only</p><section class=\"metrics\"><div class=\"metric\">P99 <strong>320 ms</strong></div></section><details><summary>Evidence</summary>Sample data</details><input data-filter placeholder=\"Filter rows\"><table data-sortable><thead><tr><th>Time</th><th>Latency</th></tr></thead><tbody><tr><td>10:00</td><td>180</td></tr><tr><td>10:01</td><td>320</td></tr></tbody></table>"
}
func Name(entry, requested string) string {
	if requested != "" {
		return requested
	}
	if strings.EqualFold(filepath.Ext(entry), ".md") {
		return "default"
	}
	return "none"
}

type chart struct {
	Type   string    `json:"type"`
	Labels []string  `json:"labels"`
	Values []float64 `json:"values"`
}

func chartJSON(root, p string) (string, error) {
	if !share.PathOK(p) {
		return "", fmt.Errorf("invalid chart path")
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return "", e
	}
	defer r.Close()
	f, e := r.Open(p)
	if e != nil {
		return "", e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 1<<20))
	if e != nil {
		return "", e
	}
	var c chart
	if json.Unmarshal(b, &c) != nil || len(c.Labels) == 0 || len(c.Labels) != len(c.Values) || len(c.Labels) > 5000 || (c.Type != "line" && c.Type != "bar") {
		return "", fmt.Errorf("invalid chart")
	}
	for _, v := range c.Values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", fmt.Errorf("invalid chart value")
		}
	}
	b, e = json.Marshal(c)
	return string(b), e
}

var tags = fields("header main section article footer h1 h2 h3 h4 h5 h6 p div span strong b em i small mark del s sub sup ul ol li dl dt dd blockquote pre code details summary table thead tbody tfoot tr th td a img br hr input label button")

func fields(s string) map[string]bool {
	m := map[string]bool{}
	for _, v := range strings.Fields(s) {
		m[v] = true
	}
	return m
}
func safeURL(s string) bool {
	if strings.HasPrefix(s, "#") {
		return true
	}
	return share.PathOK(s) && !strings.ContainsAny(s, "?#%")
}
func clean(n *html.Node, root string, features map[string]bool) error {
	if n.Type == html.ElementNode {
		if !tags[n.Data] {
			return fmt.Errorf("unsupported element %s", n.Data)
		}
		attrs := []html.Attribute{}
		for _, a := range n.Attr {
			if a.Namespace != "" {
				continue
			}
			switch a.Key {
			case "class", "id", "title", "open", "alt", "colspan", "rowspan", "placeholder", "data-sortable", "data-filter", "aria-label":
				attrs = append(attrs, a)
				if a.Key == "class" && strings.Contains(a.Val, "language-mermaid") {
					features["mermaid"] = true
				}
				if a.Key == "class" && strings.Contains(a.Val, "language-") {
					features["highlight"] = true
				}
			case "src", "href":
				if safeURL(a.Val) {
					attrs = append(attrs, a)
				}
			case "data-source":
				if n.Data == "div" {
					v, e := chartJSON(root, a.Val)
					if e != nil {
						return e
					}
					attrs = append(attrs, html.Attribute{Key: "data-chart", Val: v})
					features["charts"] = true
				}
			}
		}
		n.Attr = attrs
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if e := clean(c, root, features); e != nil {
			return e
		}
	}
	return nil
}

var layout = template.Must(template.New("page").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Shared document</title>{{if .CSS}}<style>{{.CSS}}</style>{{end}}</head><body class="template-{{.Name}} style-{{.Style}}">{{.Body}}{{range .Scripts}}<script>{{.}}</script>{{end}}</body></html>`))

func Build(stage, entry, name string) error {
	return BuildPresentation(stage, entry, name, DefaultStyle(name))
}
func BuildPresentation(stage, entry, name, style string) error {
	if _, ok := Lookup(name); !ok && name != "custom" {
		return fmt.Errorf("unknown template")
	}
	if name == "none" {
		if style != "none" {
			return fmt.Errorf("standalone HTML requires style none")
		}
		return nil
	}
	root := filepath.Join(stage, "files")
	b, e := os.ReadFile(filepath.Join(root, entry))
	if e != nil {
		return e
	}
	if len(b) > 8<<20 {
		return fmt.Errorf("template source too large")
	}
	if strings.EqualFold(filepath.Ext(entry), ".md") {
		var out bytes.Buffer
		if e = goldmark.New(goldmark.WithExtensions(extension.GFM)).Convert(b, &out); e != nil {
			return e
		}
		b = out.Bytes()
	}
	nodes, e := html.ParseFragment(bytes.NewReader(b), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if e != nil {
		return e
	}
	features := map[string]bool{}

	for _, n := range nodes {
		if e = clean(n, filepath.Join(root, filepath.Dir(entry)), features); e != nil {
			return e
		}
		if e = embedImages(n, filepath.Join(root, filepath.Dir(entry))); e != nil {
			return e
		}

	}
	body, e := compose(stage, entry, name, nodes, features)
	if e != nil {
		return e
	}
	css, e := stylesheet(stage, name, style)
	if e != nil {
		return e
	}
	var scripts []template.JS
	for _, f := range []struct{ k, p string }{{"charts", "echarts.min.js"}, {"highlight", "highlight.min.js"}, {"mermaid", "mermaid.min.js"}} {
		if features[f.k] {
			v, e := assets.ReadFile("assets/" + f.p)
			if e == nil {
				scripts = append(scripts, template.JS(v))
			}
		}
	}
	js, _ := assets.ReadFile("assets/ui.js")
	scripts = append(scripts, template.JS(js))
	dir := filepath.Join(stage, "rendered")
	if e = os.MkdirAll(filepath.Join(dir, filepath.Dir(entry)), 0700); e != nil {
		return e
	}
	f, e := os.Create(filepath.Join(dir, entry))
	if e != nil {
		return e
	}
	defer f.Close()
	return layout.Execute(f, struct {
		Name    string
		Style   string
		CSS     template.CSS
		Body    template.HTML
		Scripts []template.JS
	}{name, style, template.CSS(css), template.HTML(body), scripts})
}
func HashScripts(b []byte) []string { // hashes for exactly the inline scripts emitted by the renderer
	doc, e := html.Parse(bytes.NewReader(b))
	if e != nil {
		return nil
	}
	out := []string{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" && n.FirstChild != nil {
			h := sha256.Sum256([]byte(n.FirstChild.Data))
			out = append(out, "'sha256-"+base64.StdEncoding.EncodeToString(h[:])+"'")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

// inlineResource reads a bounded local resource. The document remains isolated
// even when the browser refuses cookies on opaque-origin subrequests.
func inlineResource(root, ref string) ([]byte, error) {
	if !safeURL(ref) || strings.HasPrefix(ref, "#") {
		return nil, fmt.Errorf("unsupported resource reference")
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	f, e := r.Open(ref)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if e != nil || len(b) > 16<<20 {
		return nil, fmt.Errorf("resource too large")
	}
	return b, nil
}
func getAttr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}
func removeAttr(n *html.Node, k string) {
	out := n.Attr[:0]
	for _, a := range n.Attr {
		if a.Key != k {
			out = append(out, a)
		}
	}
	n.Attr = out
}
func putAttr(n *html.Node, k, v string) {
	removeAttr(n, k)
	n.Attr = append(n.Attr, html.Attribute{Key: k, Val: v})
}
func dataImage(root, ref string) (string, error) {
	if strings.HasPrefix(ref, "data:") {
		return ref, nil
	}
	b, e := inlineResource(root, ref)
	if e != nil {
		return "", e
	}
	typ := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}[strings.ToLower(filepath.Ext(ref))]
	if typ == "" {
		return "", fmt.Errorf("unsupported image type")
	}
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}
func embedImages(n *html.Node, root string) error {
	if n.Type == html.ElementNode && n.Data == "img" {
		if v := getAttr(n, "src"); v != "" {
			d, e := dataImage(root, v)
			if e != nil {
				return e
			}
			putAttr(n, "src", d)
		}
		removeAttr(n, "srcset")
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if e := embedImages(c, root); e != nil {
			return e
		}
	}
	return nil
}
func standalone(stage, entry string) error {
	root := filepath.Join(stage, "files", filepath.Dir(entry))
	b, e := inlineResource(root, filepath.Base(entry))
	if e != nil {
		return e
	}
	doc, e := html.Parse(bytes.NewReader(b))
	if e != nil {
		return e
	}
	if e = embedImages(doc, root); e != nil {
		return e
	}
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script":
				if src := getAttr(n, "src"); src != "" {
					b, e := inlineResource(root, src)
					if e != nil {
						return e
					}
					if strings.Contains(strings.ToLower(string(b)), "</script") {
						return fmt.Errorf("script contains closing HTML tag")
					}
					removeAttr(n, "src")
					removeAttr(n, "integrity")
					for n.FirstChild != nil {
						n.RemoveChild(n.FirstChild)
					}
					n.AppendChild(&html.Node{Type: html.TextNode, Data: string(b)})
				}
			case "link":
				if strings.EqualFold(getAttr(n, "rel"), "stylesheet") {
					b, e := inlineResource(root, getAttr(n, "href"))
					if e != nil {
						return e
					}
					if strings.Contains(strings.ToLower(string(b)), "</style") {
						return fmt.Errorf("stylesheet contains closing HTML tag")
					}
					n.Data = "style"
					n.DataAtom = atom.Style
					n.Attr = nil
					n.AppendChild(&html.Node{Type: html.TextNode, Data: string(b)})
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if e := walk(c); e != nil {
				return e
			}
		}
		return nil
	}
	if e = walk(doc); e != nil {
		return e
	}
	var out bytes.Buffer
	if e = html.Render(&out, doc); e != nil {
		return e
	}
	if out.Len() > 48<<20 {
		return fmt.Errorf("rendered document too large")
	}
	p := filepath.Join(stage, "rendered", entry)
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	return os.WriteFile(p, out.Bytes(), 0600)
}
func BuildAll(stage, entry, name string) error {
	return BuildAllPresentation(stage, entry, name, DefaultStyle(name))
}
func BuildAllPresentation(stage, entry, name, style string) error {
	if e := BuildPresentation(stage, entry, name, style); e != nil {
		return e
	}
	root := filepath.Join(stage, "files")
	var rendered int64
	return filepath.Walk(root, func(p string, i os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if i.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		ext := strings.ToLower(filepath.Ext(rel))
		if ext != ".html" && ext != ".htm" {
			return nil
		}
		if rel == entry && name != "none" {
			return nil
		}
		if e = standalone(stage, rel); e != nil {
			return e
		}
		st, e := os.Stat(filepath.Join(stage, "rendered", rel))
		if e != nil {
			return e
		}
		rendered += st.Size()
		if rendered > 200<<20 {
			return fmt.Errorf("rendered resources limit")
		}
		return nil
	})
}
