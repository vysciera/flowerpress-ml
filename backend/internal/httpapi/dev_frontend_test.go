package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDevelopmentFrontendFallbackRedirectsToVite(t *testing.T) {
	s := &Server{config: Config{AppEnv: "development", DevFrontendURL: "http://localhost:5173"}}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/account/health?tab=discovery", nil)
	s.serveFrontend(recorder, request)
	if recorder.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusTemporaryRedirect)
	}
	if got := recorder.Header().Get("Location"); got != "http://localhost:5173/account/health?tab=discovery" {
		t.Fatalf("location = %q", got)
	}
}
