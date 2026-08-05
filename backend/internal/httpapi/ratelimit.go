package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type rateEntry struct {
	count int
	reset time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	entries map[string]rateEntry
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{entries: make(map[string]rateEntry)}
}

func clientAddress(r *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); forwarded != "" {
		return forwarded
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func (l *rateLimiter) allow(key string, maximum int, window time.Duration, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, exists := l.entries[key]
	if !exists || !now.Before(entry.reset) {
		l.entries[key] = rateEntry{count: 1, reset: now.Add(window)}
		return true
	}
	if entry.count >= maximum {
		return false
	}
	entry.count++
	l.entries[key] = entry
	if len(l.entries) > 4096 {
		for candidate, value := range l.entries {
			if !now.Before(value.reset) {
				delete(l.entries, candidate)
			}
		}
	}
	return true
}

func (s *Server) rateLimit(bucket string, maximum int, window time.Duration, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := bucket + ":" + clientAddress(r)
		if !s.limiter.allow(key, maximum, window, time.Now()) {
			s.store.AppendAudit("anonymous", "rate-limit", bucket, "", map[string]any{"remote_address": clientAddress(r)})
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "too many attempts; try again later")
			return
		}
		next(w, r)
	}
}
