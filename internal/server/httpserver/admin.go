package httpserver

import (
	"crypto/subtle"  // Constant-time comparison (stops timing attacks when checking secret tokens)
	"encoding/json"  // Converts Go maps/structs into JSON for /healthz and /readyz
	"net/http"       // Standard Go HTTP server and ServeMux router
	"net/http/pprof" // Go's built-in CPU, RAM (heap), and goroutine X-ray diagnostic tool
	"strings"        // String helpers to extract "Bearer <token>"
	"time"           // Timeouts and UTC timestamps

	"github.com/apoorvslst/go-ngrok/internal/server/registry" // Reads active tunnel count for /readyz
	"github.com/apoorvslst/go-ngrok/internal/store"           // Optional admin API for token create/list/revoke
	"github.com/prometheus/client_golang/prometheus/promhttp" // Serves Prometheus /metrics format
)

/*
================================================================================
 REAL-WORLD EXAMPLE: The Staff-Only Back Office (:9090 Admin Server)
================================================================================

Port :8080 is for public internet visitors. Port :9090 is strictly for internal
operations (Docker, Prometheus, and YOU):
1. /healthz       -> Docker asks every 10s: "Are you alive?"
2. /readyz        -> Load balancer asks: "Are you ready to route traffic?"
3. /metrics       -> Prometheus scrapes live counters, gauges & latency histograms.
4. /debug/pprof/  -> Read-only X-ray tool so YOU can inspect RAM & goroutines
                     (locked behind an AdminToken so strangers get 401!).
================================================================================
*/

// requireBearerToken protects sensitive diagnostic routes (like /debug/pprof/)
// by requiring header: "Authorization: Bearer <expectedToken>".
func requireBearerToken(expectedToken string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Fail closed: if no admin token is set, never expose pprof.
		if expectedToken == "" {
			http.Error(w, "401 Unauthorized: admin token not configured", http.StatusUnauthorized)
			return
		}

		// Extract the token after "Bearer ".
		auth := r.Header.Get("Authorization")
		token := strings.TrimPrefix(auth, "Bearer ")

		// ConstantTimeCompare checks every byte in the exact same duration so an attacker
		// cannot guess the token character-by-character by measuring response time.
		if auth == token || subtle.ConstantTimeCompare([]byte(token), []byte(expectedToken)) != 1 {
			http.Error(w, "401 Unauthorized: invalid admin token", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r) // Token valid — allow access
	})
}

// NewAdminServer builds the private observability server (e.g. ":9090").
// Kept backwards-compatible; pass a Store via NewAdminServerWithStore to enable
// the protected /api/admin/* JSON API for web dashboards.
func NewAdminServer(addr string, reg *registry.Registry, adminToken string) *http.Server {
	return NewAdminServerWithStore(addr, reg, nil, "", adminToken)
}

// NewAdminServerWithStore builds the private admin server (":9090") with both
// observability routes and the Bearer-protected /api/admin/* JSON API.
// It uses a fresh http.NewServeMux() instead of the global http.DefaultServeMux
// so importing net/http/pprof never leaks diagnostic routes onto public port :8080.
func NewAdminServerWithStore(addr string, reg *registry.Registry, st store.Store, domainRoot, adminToken string) *http.Server {
	mux := http.NewServeMux() // Private, isolated URL router just for :9090

	// 1. Prometheus scrape endpoint (CORS-enabled so web admin dashboards can inspect live metrics)
	mux.Handle("/metrics", withAdminCORS(promhttp.Handler()))

	// 2. Liveness probe: returns 200 OK if the server process is running
	mux.Handle("/healthz", withAdminCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"time":   time.Now().UTC().Format(time.RFC3339),
		})
	})))

	// 3. Readiness probe: returns 200 OK once the tunnel registry is initialized
	mux.Handle("/readyz", withAdminCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reg == nil {
			http.Error(w, `{"status":"not ready"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":         "ready",
			"active_tunnels": reg.ActiveCount(),
		})
	})))

	// 4. Token-protected pprof endpoints for live RAM / CPU / goroutine inspection
	pprofMux := http.NewServeMux()
	pprofMux.HandleFunc("/debug/pprof/", pprof.Index)
	pprofMux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	pprofMux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	pprofMux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	pprofMux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	mux.Handle("/debug/pprof/", requireBearerToken(adminToken, pprofMux))

	// 5. Token-protected JSON API for web dashboards (list tunnels, create/list/revoke tokens)
	registerAdminAPI(mux, reg, st, domainRoot, adminToken)

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second, // Anti-Slowloris header timeout
	}
}
