package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

func TestClientAddressTrustsOnlyPrivateProxyPeers(t *testing.T) {
	tests := []struct {
		name       string
		trustProxy bool
		remoteAddr string
		forwarded  string
		want       string
	}{
		{name: "trusted docker proxy", trustProxy: true, remoteAddr: "172.18.0.4:43122", forwarded: "198.51.100.9, 203.0.113.17", want: "203.0.113.17"},
		{name: "proxy trust disabled", trustProxy: false, remoteAddr: "172.18.0.4:43122", forwarded: "203.0.113.17", want: "172.18.0.4"},
		{name: "public peer cannot spoof", trustProxy: true, remoteAddr: "198.51.100.22:43122", forwarded: "203.0.113.17", want: "198.51.100.22"},
		{name: "malformed forwarded falls back", trustProxy: true, remoteAddr: "127.0.0.1:43122", forwarded: "not-an-ip", want: "127.0.0.1"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := &Server{config: Config{TrustProxy: test.trustProxy}}
			req := httptest.NewRequest(http.MethodGet, "http://flowerpress.test/", nil)
			req.RemoteAddr = test.remoteAddr
			req.Header.Set("X-Forwarded-For", test.forwarded)
			if got := s.clientAddress(req); got != test.want {
				t.Fatalf("clientAddress() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRuntimeHealthAndDrainReadiness(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sessions, err := auth.NewSessionManager("01234567890123456789012345678901", false)
	if err != nil {
		t.Fatal(err)
	}
	app := New(Config{
		DataDir: dataDir,
		Version: "v-test",
		Commit:  "abc123",
		Logger:  slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}, st, sessions)

	health := httptest.NewRecorder()
	app.Handler().ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d", health.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(health.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["status"] != "ok" || payload["version"] != "v-test" || payload["commit"] != "abc123" {
		t.Fatalf("health payload = %#v", payload)
	}
	if health.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("health Cache-Control = %q", health.Header().Get("Cache-Control"))
	}

	ready := httptest.NewRecorder()
	app.Handler().ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusOK {
		t.Fatalf("ready status = %d: %s", ready.Code, ready.Body.String())
	}

	app.BeginShutdown()
	draining := httptest.NewRecorder()
	app.Handler().ServeHTTP(draining, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if draining.Code != http.StatusServiceUnavailable {
		t.Fatalf("draining readiness = %d, want %d", draining.Code, http.StatusServiceUnavailable)
	}
}
