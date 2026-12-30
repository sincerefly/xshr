package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/sincerefly/xshr/internal/share"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type StyleDefinition struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

func Styles() []StyleDefinition {
	return []StyleDefinition{{"auto", "1", "System light or dark"}, {"light", "1", "Light palette"}, {"dark", "1", "Dark palette"}, {"nord", "1", "Nord-inspired dark palette"}, {"none", "1", "No CSS injection"}}
}
func LookupStyle(name string) (StyleDefinition, bool) {
	for _, s := range Styles() {
		if s.Name == name {
			return s, true
		}
	}
	return StyleDefinition{}, false
}
func DefaultStyle(name string) string {
	if name == "none" {
		return "none"
	}
	return "auto"
}
func TemplateSource(name string) (string, error) {
	b, e := assets.ReadFile("templates/" + name + ".html")
	return string(b), e
}
func StyleSource(name string) (string, error) {
	if name == "none" {
		return "", nil
	}
	b, e := assets.ReadFile("styles/" + name + ".css")
	return string(b), e
}
func customResource(stage, name string) ([]byte, error) {
	f, e := os.Open(filepath.Join(stage, "presentation", name))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, share.MaxPresentationBytes+1))
	if e != nil || len(b) == 0 || int64(len(b)) > share.MaxPresentationBytes || !utf8.Valid(b) {
		return nil, fmt.Errorf("invalid presentation resource")
	}
	return b, nil
}
func digest(b []byte) string { h := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(h[:]) }
func Versions(stage, name, style string) (string, string, error) {
	var tv, sv string
	if name == "custom" {
		b, e := customResource(stage, "template.html")
		if e != nil {
			return "", "", e
		}
		tv = digest(b)
	} else {
		d, ok := Lookup(name)
		if !ok {
			return "", "", fmt.Errorf("unknown template")
		}
		tv = d.Version
	}
	if style == "custom" {
		b, e := customResource(stage, "style.css")
		if e != nil {
			return "", "", e
		}
		sv = digest(b)
	} else {
		d, ok := LookupStyle(style)
		if !ok {
			return "", "", fmt.Errorf("unknown style")
		}
		sv = d.Version
	}
	return tv, sv, nil
}
func compose(stage, entry, name string, content []*html.Node, features map[string]bool) (string, error) {
	var src []byte
	var err error
	if name == "custom" {
		src, err = customResource(stage, "template.html")
	} else {
		src, err = assets.ReadFile("templates/" + name + ".html")
	}
	if err != nil {
		return "", err
	}
	wrapper := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(bytes.NewReader(src), wrapper)
	if err != nil {
		return "", err
	}
	var slot *html.Node
	var count int
	var scan func(*html.Node)
	scan = func(n *html.Node) {
		if n.Type == html.CommentNode && strings.TrimSpace(n.Data) == "xshr:content" {
			slot = n
			count++
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			scan(c)
		}
	}
	root := filepath.Join(stage, "files", filepath.Dir(entry))
	for _, n := range nodes {
		if err = clean(n, root, features); err != nil {
			return "", err
		}
		if err = embedImages(n, root); err != nil {
			return "", err
		}
		wrapper.AppendChild(n)
		scan(n)
	}
	if count != 1 || slot.Parent == nil || slot.Parent == wrapper {
		return "", fmt.Errorf("layout requires exactly one nested <!-- xshr:content --> slot")
	}
	// Restrict structural placement to containers that accept arbitrary flow content.
	if !fields("main article section div")[slot.Parent.Data] {
		return "", fmt.Errorf("content slot must be in a flow container")
	}
	for _, n := range content {
		slot.Parent.InsertBefore(n, slot)
	}
	slot.Parent.RemoveChild(slot)
	var out bytes.Buffer
	for c := wrapper.FirstChild; c != nil; c = c.NextSibling {
		if err = html.Render(&out, c); err != nil {
			return "", err
		}
	}
	return out.String(), nil
}
func stylesheet(stage, name, style string) ([]byte, error) {
	if style == "none" {
		return nil, nil
	}
	var theme []byte
	var e error
	if style == "custom" {
		theme, e = customResource(stage, "style.css")
	} else {
		theme, e = assets.ReadFile("styles/" + style + ".css")
	}
	if e != nil {
		return nil, e
	}
	// Prevent raw-text HTML escape. External resources are forbidden by CSP;
	// custom styles are intentionally self-contained, no imports or URLs.
	lower := strings.ToLower(string(theme))
	if style == "custom" && (strings.Contains(lower, "</style") || strings.Contains(lower, "@import") || strings.Contains(lower, "url(")) {
		return nil, fmt.Errorf("custom CSS must be self-contained")
	}
	base, e := assets.ReadFile("styles/base.css")
	if e != nil {
		return nil, e
	}
	var geometry []byte
	if name != "custom" {
		geometry, e = assets.ReadFile("templates/" + name + ".css")
		if e != nil {
			return nil, e
		}
	}
	if style == "custom" {
		defaults, e := assets.ReadFile("styles/auto.css")
		if e != nil {
			return nil, e
		}
		return bytes.Join([][]byte{base, geometry, defaults, theme}, []byte("\n")), nil
	}
	return bytes.Join([][]byte{base, geometry, theme}, []byte("\n")), nil
}
