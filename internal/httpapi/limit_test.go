package httpapi

import (
	"fmt"
	"github.com/sincerefly/xshr/internal/config"
	"github.com/sincerefly/xshr/internal/store"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFailureLimiter(t *testing.T) {
	l := newFailureLimiter([]string{"127.0.0.1/32"})
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	r.Header.Set("X-Forwarded-For", "192.0.2.99")
	if l.source(r) != "192.0.2.10" {
		t.Fatal("untrusted forwarding accepted")
	}
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "192.0.2.99, 192.0.2.10")
	if l.source(r) != "192.0.2.10" {
		t.Fatal("wrong forwarded hop")
	}
	now := time.Now()
	for i := 0; i < failureLimit; i++ {
		l.record(l.source(r), now)
	}
	if !l.blocked("192.0.2.10", now) || l.blocked("192.0.2.99", now) || l.blocked("192.0.2.10", now.Add(time.Minute)) {
		t.Fatal("isolation/expiry")
	}
	for i := 0; i < maxSources+1; i++ {
		l.record(fmt.Sprint(i), now)
	}
	if len(l.buckets) != maxSources {
		t.Fatal("unbounded map")
	}
	l.record("new", now.Add(time.Minute))
	if len(l.buckets) != 1 {
		t.Fatal("expired entries not removed")
	}
}
func TestReadiness(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := New(config.Server{MaxConcurrent: 1, MinFree: 1 << 62}, s)
	call := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	w := call("/readyz")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"publish_ready":false`) {
		t.Fatal("low disk readiness", w.Code)
	}
	if err = os.Remove(filepath.Join(dir, ".staging")); err != nil {
		t.Fatal(err)
	}
	if call("/readyz").Code != 503 || call("/healthz").Code != 200 {
		t.Fatal("storage readiness")
	}
}

func TestHTTPRateLimitIsolation(t *testing.T) {
	s, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := New(config.Server{MaxConcurrent: 1}, s)
	call := func(ip, path string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for i := 0; i < failureLimit; i++ {
		if call("192.0.2.1", "/missing") != 404 {
			t.Fatal("unexpected status")
		}
	}
	if call("192.0.2.1", "/missing") != 429 || call("192.0.2.2", "/missing") != 404 || call("192.0.2.1", "/healthz") != 200 {
		t.Fatal("rate limit not isolated")
	}
}
