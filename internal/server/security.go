package server

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// rateLimiter tracks per-IP request windows for API and pairing endpoints.
type rateLimiter struct {
	mu      sync.Mutex
	apiHits map[string]*windowBucket
	pairHit map[string]*pairBucket
}

type windowBucket struct {
	count int
	reset time.Time
}

type pairBucket struct {
	attempts    int
	failures    int
	resetAt     time.Time
	lockedUntil time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		apiHits: make(map[string]*windowBucket),
		pairHit: make(map[string]*pairBucket),
	}
}

// allowAPI enforces 60 requests/min per IP. Returns (allowed, retryAfterSec).
func (rl *rateLimiter) allowAPI(ip string) (bool, int) {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.apiHits[ip]
	if !ok || now.After(b.reset) {
		rl.apiHits[ip] = &windowBucket{count: 1, reset: now.Add(time.Minute)}
		return true, 0
	}
	if b.count >= 60 {
		retry := int(time.Until(b.reset).Seconds()) + 1
		if retry < 1 {
			retry = 1
		}
		return false, retry
	}
	b.count++
	return true, 0
}

// allowPair enforces 10 pairing attempts/hour per IP with progressive lockout on failures.
func (rl *rateLimiter) allowPair(ip string) (bool, int) {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.pairHit[ip]
	if !ok || now.After(b.resetAt) {
		rl.pairHit[ip] = &pairBucket{attempts: 1, resetAt: now.Add(time.Hour)}
		return true, 0
	}
	if now.Before(b.lockedUntil) {
		retry := int(time.Until(b.lockedUntil).Seconds()) + 1
		return false, retry
	}
	if b.attempts >= 10 {
		retry := int(time.Until(b.resetAt).Seconds()) + 1
		return false, retry
	}
	b.attempts++
	return true, 0
}

func (rl *rateLimiter) recordPairResult(ip string, ok bool) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	b, exists := rl.pairHit[ip]
	if !exists {
		return
	}
	if ok {
		delete(rl.pairHit, ip)
		return
	}
	b.failures++
	// Progressive lockout: 5s, 15s, 60s, 300s...
	if b.failures >= 3 {
		shift := b.failures - 3
		if shift > 6 {
			shift = 6
		}
		b.lockedUntil = time.Now().Add(time.Duration(5<<shift) * time.Second)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' wss:; frame-ancestors 'none'")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func extractIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return strings.TrimSpace(remoteAddr)
	}
	return host
}

func isLoopbackIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	return ip != nil && ip.IsLoopback()
}

func isAllowedOrigin(origin string, r *http.Request, localIPs []string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	origHost := stripPort(u.Host)
	reqHost := stripPort(r.Host)
	if reqHost != "" && strings.EqualFold(origHost, reqHost) {
		return true
	}
	if strings.EqualFold(origHost, "localhost") || origHost == "127.0.0.1" || origHost == "::1" {
		return true
	}
	for _, lip := range localIPs {
		if origHost == lip {
			return true
		}
	}
	return false
}

func stripPort(hostport string) string {
	if strings.HasPrefix(hostport, "[") {
		if h, _, err := net.SplitHostPort(hostport); err == nil {
			return h
		}
		return strings.Trim(hostport, "[]")
	}
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}
