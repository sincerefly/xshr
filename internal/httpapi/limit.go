package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const failureLimit = 600
const maxSources = 4096

type failureBucket struct {
	since    time.Time
	failures int
}
type failureLimiter struct {
	mu        sync.Mutex
	buckets   map[string]failureBucket
	trusted   []netip.Prefix
	lastSweep time.Time
}

func newFailureLimiter(proxies []string) *failureLimiter {
	l := &failureLimiter{buckets: make(map[string]failureBucket)}
	for _, p := range proxies {
		if prefix, err := netip.ParsePrefix(p); err == nil {
			l.trusted = append(l.trusted, prefix)
		}
	}
	return l
}
func (l *failureLimiter) isTrusted(ip netip.Addr) bool {
	for _, p := range l.trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
func (l *failureLimiter) source(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	ip = ip.Unmap()
	// Only walk forwarded hops supplied through explicitly trusted proxies.
	if l.isTrusted(ip) {
		parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		for i := len(parts) - 1; i >= 0 && l.isTrusted(ip); i-- {
			next, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
			if err != nil {
				break
			}
			ip = next.Unmap()
		}
	}
	return ip.String()
}
func (l *failureLimiter) blocked(source string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[source]
	return now.Sub(b.since) < time.Minute && b.failures >= failureLimit
}
func (l *failureLimiter) record(source string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= time.Minute {
		for k, b := range l.buckets {
			if now.Sub(b.since) >= time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}
	b, ok := l.buckets[source]
	// Bound memory without creating a shared denial bucket for unrelated clients.
	if !ok && len(l.buckets) >= maxSources {
		return
	}
	if !ok || now.Sub(b.since) >= time.Minute {
		b = failureBucket{since: now}
	}
	if b.failures < failureLimit {
		b.failures++
	}
	l.buckets[source] = b
}
