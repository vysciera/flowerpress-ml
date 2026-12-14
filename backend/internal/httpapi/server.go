// Package httpapi is Flowerpress's HTTP surface: the owner's API (the
// Sovereign), the Witness API behind the membrane, gated media bytes, site
// files and the embedded frontend.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/media"
	"neworigami/internal/store"
)

// Config is what the server needs from the environment.
type Config struct {
	DataDir        string
	BaseURL        string // canonical public origin, no trailing slash
	SetupToken     string
	TrustProxy     bool
	MaxUploadBytes int64
	Development    bool
	DevFrontendURL string
	Version        string
	Commit         string
	LastFMAPIKey   string
}

// Server holds the handlers' dependencies.
type Server struct {
	cfg     Config
	store   *store.Store
	lib     *media.Library
	tools   media.Tools
	cookies *auth.Cookies
	log     *slog.Logger
	web     fs.FS // built frontend; nil serves a placeholder
	mux     *http.ServeMux

	limits   sync.Map // name -> *limiter
	draining atomic.Bool
	restore  atomic.Bool
	wake     chan struct{} // nudges the media worker

	ops      operations
	opCtx    context.Context // ends when the server drains
	opCancel context.CancelFunc
}

// New wires the routes.
func New(cfg Config, st *store.Store, lib *media.Library, tools media.Tools, cookies *auth.Cookies, log *slog.Logger, web fs.FS) *Server {
	if cfg.MaxUploadBytes <= 0 {
		cfg.MaxUploadBytes = 500 << 20
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	s := &Server{cfg: cfg, store: st, lib: lib, tools: tools, cookies: cookies, log: log, web: web,
		mux: http.NewServeMux(), wake: make(chan struct{}, 1)}
	s.opCtx, s.opCancel = context.WithCancel(context.Background())
	s.routes()
	return s
}

// Handler is the full middleware stack.
func (s *Server) Handler() http.Handler {
	return s.recoverPanic(s.securityHeaders(s.logRequests(s.csrfCookie(s.mux))))
}

// Drain makes /readyz fail so the proxy stops sending work.
func (s *Server) Drain() {
	s.draining.Store(true)
	s.opCancel()
}

// --- middleware ---------------------------------------------------------------

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		if s.cookies.Secure {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.log.Error("panic", "value", v, "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			return
		}
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

func (s *Server) csrfCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.cookies.EnsureCSRF(w, r)
		next.ServeHTTP(w, r)
	})
}

// handler is a JSON endpoint: it returns a value to encode or an error to map.
type handler func(w http.ResponseWriter, r *http.Request) (any, error)

// public: no session needed. Unsafe methods still need the CSRF pair.
func (s *Server) public(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !safeMethod(r.Method) && !s.cookies.ValidCSRF(r) {
			writeError(w, http.StatusForbidden, "the form expired; reload the page and try again")
			return
		}
		s.respond(w, r, h)
	}
}

// owner: a valid session for the current session version.
func (s *Server) owner(h handler) http.HandlerFunc {
	return s.public(func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !s.isOwner(r) {
			return nil, errUnauthorized
		}
		return h(w, r)
	})
}

func (s *Server) isOwner(r *http.Request) bool {
	version, ok := s.cookies.SessionVersion(r)
	if !ok {
		return false
	}
	o, err := s.store.GetOwner()
	return err == nil && o.SessionVersion == version
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func (s *Server) respond(w http.ResponseWriter, r *http.Request, h handler) {
	v, err := h(w, r)
	if err != nil {
		status, message := s.mapError(r, err)
		writeError(w, status, message)
		return
	}
	if v == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if c, ok := v.(created); ok {
		writeJSON(w, http.StatusCreated, c.v)
		return
	}
	if a, ok := v.(acceptedOp); ok {
		writeJSON(w, http.StatusAccepted, a.Operation)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type created struct{ v any }

// httpError is an error with a status, for handlers to return.
type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

func fail(status int, message string) error { return &httpError{status, message} }

var errUnauthorized = fail(http.StatusUnauthorized, "authentication required")

func (s *Server) mapError(r *http.Request, err error) (int, string) {
	var h *httpError
	var mb *http.MaxBytesError
	switch {
	case errors.As(err, &h):
		return h.status, h.message
	case store.IsValidation(err):
		return http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound, "not found"
	case errors.Is(err, store.ErrConflict):
		return http.StatusConflict, "this changed since you opened it; reload and try again"
	case errors.As(err, &mb), errors.Is(err, media.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "the upload is too large"
	case errors.Is(err, media.ErrUnsupported):
		return http.StatusUnsupportedMediaType, err.Error()
	}
	s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	return http.StatusInternalServerError, "something went wrong"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// decode reads one JSON object (at most 1 MiB, unknown fields refused).
func decode(r *http.Request, v any) error {
	body := http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fail(http.StatusBadRequest, "invalid request: "+strings.TrimPrefix(err.Error(), "json: "))
	}
	if dec.More() {
		return fail(http.StatusBadRequest, "invalid request: one JSON object expected")
	}
	_, _ = io.Copy(io.Discard, body)
	return nil
}

// --- client address and rate limits ----------------------------------------

// clientIP is the peer, or with TRUST_PROXY the rightmost forwarded address
// when the peer itself is private (the local proxy).
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil || !s.cfg.TrustProxy || !(peer.IsPrivate() || peer.IsLoopback() || peer.IsLinkLocalUnicast()) {
		return host
	}
	hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			continue
		}
		if !(addr.IsPrivate() || addr.IsLoopback()) || i == 0 {
			return addr.String()
		}
	}
	return host
}

type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
	noted  map[string]time.Time // last refusal written to the audit log
}

// allow reports whether key may act again under the named limit.
func (s *Server) allow(name, key string, max int, window time.Duration) bool {
	v, _ := s.limits.LoadOrStore(name, &limiter{max: max, window: window, hits: map[string][]time.Time{}, noted: map[string]time.Time{}})
	l := v.(*limiter)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	recent := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(l.hits) > 10000 { // prune idle keys
		for k, hits := range l.hits {
			if len(hits) == 0 || hits[len(hits)-1].Before(cutoff) {
				delete(l.hits, k)
				delete(l.noted, k)
			}
		}
	}
	if len(recent) >= l.max {
		l.hits[key] = recent
		// Record the first refusal of a window, not every one.
		if l.noted[key].Before(cutoff) {
			l.noted[key] = now
			s.store.Audit("rate-limited", name, "", key)
		}
		return false
	}
	l.hits[key] = append(recent, now)
	return true
}
