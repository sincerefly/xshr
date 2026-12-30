package share

import (
	"strings"
	"testing"
	"time"
)

func TestTTL(t *testing.T) {
	n := time.Now()
	for _, s := range []string{"0", "-1d", "999999d", "31d", "1s"} {
		if _, e := Expiry(n, s, "7d", "30d", false); e == nil {
			t.Fatal(s)
		}
	}
	x, e := Expiry(n, "1d", "7d", "30d", false)
	if e != nil || x.Sub(n) != 24*time.Hour {
		t.Fatal(x, e)
	}
	if (Meta{Expires: x}).Active(*x) {
		t.Fatal("boundary")
	}
}
func TestPaths(t *testing.T) {
	for _, s := range []string{"../a", "/a", "a//b", "a\\b", ".env", "_xshr/a", strings.Repeat("a/", 12) + "a"} {
		if PathOK(s) {
			t.Fatal(s)
		}
	}
	if !PathOK("中文/a b.html") {
		t.Fatal("valid path")
	}
}
func FuzzPath(f *testing.F) {
	f.Add("../a")
	f.Add("a/b")
	f.Fuzz(func(t *testing.T, s string) { _ = PathOK(s) })
}

func TestPresentationSizeLimit(t *testing.T) {
	for _, size := range []int64{MaxPresentationBytes - 1, MaxPresentationBytes, MaxPresentationBytes + 1} {
		m := Manifest{Entry: "index.md", Files: []File{{Part: "content", Path: "index.md", Size: 1}}, TemplateFile: &PresentationFile{Part: "layout", Size: size}}
		_, err := m.Validate(100_000_000, 500)
		if (err != nil) != (size > MaxPresentationBytes) {
			t.Fatalf("template bytes %d: %v", size, err)
		}
		m.StyleFile = m.TemplateFile
		m.TemplateFile = nil
		_, err = m.Validate(100_000_000, 500)
		if (err != nil) != (size > MaxPresentationBytes) {
			t.Fatalf("style bytes %d: %v", size, err)
		}
	}
}
