package store

import (
	"github.com/sincerefly/xshr/internal/share"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecoveryAndDelete(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	if x, e := Open(dir); e == nil {
		x.Close()
		t.Fatal("second writer")
	}
	p, clean, e := s.Stage()
	if e != nil {
		t.Fatal(e)
	}
	defer clean()
	if e = WriteFile(filepath.Join(p, "files/index.md"), strings.NewReader("ok"), 2); e != nil {
		t.Fatal(e)
	}
	k := Key{"example", share.Random(16)}
	m, secret, e := s.Commit(k, p, "", share.Meta{Entry: "index.md", Template: "none"}, func(n time.Time, _ *share.Meta) (*time.Time, error) { return share.Expiry(n, "1d", "7d", "30d", false) })
	if e != nil || !share.Match(secret, m.KeyHash) {
		t.Fatal(e)
	}
	s.Close()
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if x, e := s.Info(k); e != nil || !x.Expires.Equal(*m.Expires) {
		t.Fatal("recovery")
	}
	if e = s.Delete(k); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Info(k); e == nil {
		t.Fatal("still active")
	}
	if r := s.GC(false); r.Errors != 0 {
		t.Fatal(r)
	}
}
func TestCorrupt(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	k := Key{"example", share.Random(16)}
	p := s.dir(k)
	os.MkdirAll(p, 0700)
	os.WriteFile(filepath.Join(p, "meta.json"), []byte("bad"), 0600)
	s.Close()
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.Info(k); e == nil {
		t.Fatal("corrupt loaded")
	}
	s.GC(false)
	if _, e = os.Stat(p); e != nil {
		t.Fatal("corrupt deleted")
	}
}
func BenchmarkIndexLookup10000(b *testing.B) {
	s := &Store{items: map[Key]share.Meta{}, Now: time.Now}
	var k Key
	for i := 0; i < 10000; i++ {
		k = Key{"example", share.Random(16)}
		s.put(k, share.Meta{Space: k.Space, ID: k.ID})
	}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, e := s.Info(k); e != nil {
				b.Fatal(e)
			}
		}
	})
}

func TestFailedUpdateRetainsOriginal(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	stage, clean, e := s.Stage()
	if e != nil {
		t.Fatal(e)
	}
	defer clean()
	if e = WriteFile(filepath.Join(stage, "files/index.md"), strings.NewReader("original"), 8); e != nil {
		t.Fatal(e)
	}
	k := Key{"example", share.Random(16)}
	ttl := func(n time.Time, _ *share.Meta) (*time.Time, error) { return share.Expiry(n, "1d", "7d", "30d", false) }
	m, _, e := s.Commit(k, stage, "", share.Meta{Entry: "index.md", Template: "none"}, ttl)
	if e != nil {
		t.Fatal(e)
	}
	// A staging directory that disappeared before sync simulates a failed write.
	stage2, clean2, e := s.Stage()
	if e != nil {
		t.Fatal(e)
	}
	defer clean2()
	if e = os.RemoveAll(stage2); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.Commit(k, stage2, m.Revision, share.Meta{Entry: "index.md", Template: "none"}, ttl); e == nil {
		t.Fatal("expected failure")
	}
	got, e := s.Info(k)
	if e != nil || got.Revision != m.Revision {
		t.Fatal("revision lost", e)
	}
	b, e := os.ReadFile(filepath.Join(s.dir(k), "versions", m.Revision, "files/index.md"))
	if e != nil || string(b) != "original" {
		t.Fatal("original lost", e)
	}
}
