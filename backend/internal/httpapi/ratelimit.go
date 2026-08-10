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

func remoteIP(remoteAddr string) net.IP {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	return net.ParseIP(strings.Trim(host, "[]"))
}

func trustedProxyPeer(remoteAddr string) bool {
	ip := remoteIP(remoteAddr)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

func lastForwardedIP(value string) string {
	forwarded := ""
	for _, candidate := range strings.Split(value, ",") {
		candidate = strings.TrimSpace(candidate)
		if ip := net.ParseIP(candidate); ip != nil {
			forwarded = ip.String()
		}
	}
	return forwarded
}

func (s *Server) clientAddress(r *http.Request) string {
	peer := remoteIP(r.RemoteAddr)
	peerAddress := strings.TrimSpace(r.RemoteAddr)
	if peer != nil {
		peerAddress = peer.String()
	}
	if !s.config.TrustProxy || !trustedProxyPeer(r.RemoteAddr) {
		return peerAddress
	}
	if forwarded := lastForwardedIP(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		return forwarded
	}
	if realIP := lastForwardedIP(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	return peerAddress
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
		key := bucket + ":" + s.clientAddress(r)
		if !s.limiter.allow(key, maximum, window, time.Now()) {
			s.store.AppendAudit("anonymous", "rate-limit", bucket, "", map[string]any{"remote_address": s.clientAddress(r)})
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "too many attempts; try again later")
			return
		}
		next(w, r)
	}
}
