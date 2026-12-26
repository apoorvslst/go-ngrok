package httpserver

import (
	"bytes"
	"encoding/json"
	"net/http"          // Standard HTTP status codes and methods
	"net/http/httptest" // Fake HTTP requests & recorders for fast unit testing
	"strings"           // Substring checks for JSON assertions
	"testing"           // Go's built-in testing framework
	"time"

	"github.com/apoorvslst/go-ngrok/internal/server/registry"
	"github.com/apoorvslst/go-ngrok/internal/store"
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

func TestAdminAPI_AuthAndCORS(t *testing.T) {
	reg := registry.NewRegistry()
	mem := store.NewMemoryStore()
	srv := NewAdminServerWithStore(":0", reg, mem, "gppdev.xyz", "secret-admin")

	// 1. OPTIONS preflight succeeds for browser dashboards
	req := httptest.NewRequest(http.MethodOptions, "/api/admin/tunnels", nil)
	rr := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for CORS preflight, got %d", rr.Code)
	}

	// 2. Unauthenticated request rejected with 401
	for _, path := range []string{"/api/admin/status", "/api/admin/tunnels", "/api/admin/tokens"} {
		req = httptest.NewRequest(http.MethodGet, path, nil)
		rr = httptest.NewRecorder()
		srv.Handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for %s without token, got %d", path, rr.Code)
		}
	}

	// 3. Empty admin token fails closed
	locked := NewAdminServerWithStore(":0", reg, mem, "gppdev.xyz", "")
	req = httptest.NewRequest(http.MethodGet, "/api/admin/tunnels", nil)
	req.Header.Set("Authorization", "Bearer anything")
	rr = httptest.NewRecorder()
	locked.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when admin token is unset, got %d", rr.Code)
	}
}

func TestAdminAPI_TunnelsAndTokensLifecycle(t *testing.T) {
	reg := registry.NewRegistry()
	mem := store.NewMemoryStore()
	srv := NewAdminServerWithStore(":0", reg, mem, "gppdev.xyz", "secret-admin")

	// Register one active drone tunnel (with BasicAuth) and one in grace period.
	if err := reg.Register("drone1", nil, "10.0.0.5:51234", "super-secret-tunnel-token"); err != nil {
		t.Fatalf("register drone1: %v", err)
	}
	reg.SetBasicAuth("drone1", "control:topsecret")
	if err := reg.Register("drone2", nil, "10.0.0.6:51235", "other-token"); err != nil {
		t.Fatalf("register drone2: %v", err)
	}
	reg.MarkGracePeriod("drone2", 45*time.Second)

	// 1. GET /api/admin/status
	req := httptest.NewRequest(http.MethodGet, "/api/admin/status", nil)
	req.Header.Set("Authorization", "Bearer secret-admin")
	rr := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status code: got %d, body=%s", rr.Code, rr.Body.String())
	}
	var statusResp map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &statusResp); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if statusResp["active_tunnels"] != float64(1) || statusResp["grace_tunnels"] != float64(1) {
		t.Fatalf("unexpected tunnel counts: %+v", statusResp)
	}

	// 2. GET /api/admin/tunnels must NOT leak raw token or basic auth password
	req = httptest.NewRequest(http.MethodGet, "/api/admin/tunnels", nil)
	req.Header.Set("Authorization", "Bearer secret-admin")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("tunnels code: got %d", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, "super-secret-tunnel-token") || strings.Contains(body, "topsecret") {
		t.Fatalf("tunnels API leaked secrets: %s", body)
	}
	if !strings.Contains(body, `"https://drone1.gppdev.xyz"`) || !strings.Contains(body, `"basic_auth_enabled":true`) {
		t.Fatalf("expected drone1 public_url and basic_auth_enabled, got %s", body)
	}

	// 3. POST /api/admin/tokens creates a new tun_live_ key
	req = httptest.NewRequest(http.MethodPost, "/api/admin/tokens", bytes.NewBufferString(`{"email":"drone1@iiit.ac.in"}`))
	req.Header.Set("Authorization", "Bearer secret-admin")
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating token, got %d: %s", rr.Code, rr.Body.String())
	}
	var createResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode create token: %v", err)
	}
	if !strings.HasPrefix(createResp.Token, "tun_live_") {
		t.Fatalf("expected tun_live_ prefix, got %q", createResp.Token)
	}

	// 4. GET /api/admin/tokens lists metadata WITHOUT exposing raw token or hash
	req = httptest.NewRequest(http.MethodGet, "/api/admin/tokens", nil)
	req.Header.Set("Authorization", "Bearer secret-admin")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("list tokens code: got %d", rr.Code)
	}
	if strings.Contains(rr.Body.String(), createResp.Token) || strings.Contains(rr.Body.String(), store.HashToken(createResp.Token)) {
		t.Fatalf("list tokens leaked secret/hash: %s", rr.Body.String())
	}
	var listResp struct {
		Tokens []store.TokenInfo `json:"tokens"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list tokens: %v", err)
	}
	if len(listResp.Tokens) != 1 || !listResp.Tokens[0].Active {
		t.Fatalf("expected 1 active token, got %+v", listResp.Tokens)
	}

	// 5. DELETE /api/admin/tokens/1 revokes the token
	req = httptest.NewRequest(http.MethodDelete, "/api/admin/tokens/1", nil)
	req.Header.Set("Authorization", "Bearer secret-admin")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("revoke token code: got %d: %s", rr.Code, rr.Body.String())
	}

	// Revoked token must now fail ValidateToken
	if _, err := mem.ValidateToken(req.Context(), createResp.Token); err == nil {
		t.Fatalf("expected revoked token to fail validation")
	}
}

func TestManagedAccessRequest_ApprovalWorkflow(t *testing.T) {
	reg := registry.NewRegistry()
	mem := store.NewMemoryStore()
	srv := NewAdminServerWithStore(":0", reg, mem, "gorok.dev", "secret-admin")

	// 1. User requests access with unique username (public route, no admin token)
	submitBody := bytes.NewBufferString(`{"username":"rahul","email":"rahul@dev.io"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/public/access-request", submitBody)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on access request, got %d: %s", rr.Code, rr.Body.String())
	}
	var submitResp struct {
		RequestID  string `json:"request_id"`
		PollSecret string `json:"poll_secret"`
		Status     string `json:"status"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &submitResp); err != nil {
		t.Fatalf("decode submit response: %v", err)
	}
	if submitResp.Status != "PENDING" || submitResp.RequestID == "" || submitResp.PollSecret == "" {
		t.Fatalf("unexpected submit response: %+v", submitResp)
	}

	// 2. Before approval, user polling gets PENDING and NO token
	req = httptest.NewRequest(http.MethodGet, "/api/public/access-request/"+submitResp.RequestID+"?secret="+submitResp.PollSecret, nil)
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), "tun_live_") {
		t.Fatalf("expected PENDING with no token, got %d: %s", rr.Code, rr.Body.String())
	}

	// 3. Stranger cannot approve without ADMIN_TOKEN
	req = httptest.NewRequest(http.MethodPost, "/api/admin/access-requests/"+submitResp.RequestID+"/approve", nil)
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 approving without admin token, got %d", rr.Code)
	}

	// 4. Admin lists pending requests and sees "rahul"
	req = httptest.NewRequest(http.MethodGet, "/api/admin/access-requests", nil)
	req.Header.Set("Authorization", "Bearer secret-admin")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"rahul"`) {
		t.Fatalf("expected rahul in admin queue, got %d: %s", rr.Code, rr.Body.String())
	}

	// 5. Admin approves the request
	req = httptest.NewRequest(http.MethodPost, "/api/admin/access-requests/"+submitResp.RequestID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer secret-admin")
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin approve, got %d: %s", rr.Code, rr.Body.String())
	}

	// 6. User polls status again and now receives their real tun_live_... API key!
	req = httptest.NewRequest(http.MethodGet, "/api/public/access-request/"+submitResp.RequestID+"?secret="+submitResp.PollSecret, nil)
	rr = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 polling after approve, got %d: %s", rr.Code, rr.Body.String())
	}
	var pollResp struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &pollResp)
	if pollResp.Status != "APPROVED" || !strings.HasPrefix(pollResp.Token, "tun_live_") {
		t.Fatalf("expected APPROVED with tun_live_ token, got %+v", pollResp)
	}
}

func TestManagedAccessRequest_RateLimit(t *testing.T) {
	reg := registry.NewRegistry()
	mem := store.NewMemoryStore()
	srv := NewAdminServerWithStore(":0", reg, mem, "gorok.dev", "secret-admin")

	// Burst capacity is 5 per IP; 6th immediate request from same IP must get 429
	for i := 1; i <= 5; i++ {
		body := bytes.NewBufferString(`{"username":"spammer` + string(rune('0'+i)) + `","email":"s@dev.io"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/public/access-request", body)
		req.RemoteAddr = "198.51.100.42:54321"
		rr := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusAccepted {
			t.Fatalf("attempt %d: expected 202, got %d: %s", i, rr.Code, rr.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/public/access-request", bytes.NewBufferString(`{"username":"spammer6","email":"s@dev.io"}`))
	req.RemoteAddr = "198.51.100.42:54322"
	rr := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 6th burst request from same IP, got %d", rr.Code)
	}
}
