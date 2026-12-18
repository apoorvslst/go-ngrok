package httpserver

import (
	"net/http"          // Standard HTTP status codes and methods
	"net/http/httptest" // Fake HTTP requests & recorders for fast unit testing
	"strings"           // Substring checks for JSON assertions
	"testing"           // Go's built-in testing framework

	"github.com/apoorvslst/go-ngrok/internal/server/registry"
)

// TestAdminServer_HealthAndReady verifies /healthz and /readyz return 200 OK.
func TestAdminServer_HealthAndReady(t *testing.T) {
	reg := registry.NewRegistry()
	srv := NewAdminServer(":0", reg, "secret-admin")

	// 1. Test /healthz liveness probe
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 from /healthz, got %d", rr.Code)
	}

	// 2. Test /readyz readiness probe
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"ready"`) {
		t.Fatalf("expected ready from /readyz, got %d: %s", rr.Code, rr.Body.String())
	}
}

// TestAdminServer_PprofProtected verifies /debug/pprof/ rejects missing/wrong tokens
// and succeeds only with the matching Bearer admin token.
func TestAdminServer_PprofProtected(t *testing.T) {
	reg := registry.NewRegistry()
	srv := NewAdminServer(":0", reg, "secret-admin")

	// 1. Missing token -> 401 Unauthorized
	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	rr := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rr.Code)
	}

	// 2. Wrong token -> 401 Unauthorized
	req = httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	req.Header.Set("Authorization", "Bearer wrong-token")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", rr.Code)
	}

	// 3. Valid Bearer token -> 200 OK
	req = httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	req.Header.Set("Authorization", "Bearer secret-admin")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid token, got %d", rr.Code)
	}
}
