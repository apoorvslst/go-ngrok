package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/server/access"
	"github.com/apoorvslst/go-ngrok/internal/server/limiter"
	"github.com/apoorvslst/go-ngrok/internal/server/registry"
	"github.com/apoorvslst/go-ngrok/internal/store"
)

type tunnelListItem struct {
	Subdomain        string               `json:"subdomain"`
	PublicURL        string               `json:"public_url,omitempty"`
	State            registry.TunnelState `json:"state"`
	ClientAddr       string               `json:"client_addr"`
	CreatedAt        time.Time            `json:"created_at"`
	GraceExpiry      *time.Time           `json:"grace_expiry,omitempty"`
	BasicAuthEnabled bool                 `json:"basic_auth_enabled"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// withAdminCORS lets a frontend dashboard call the Bearer-protected admin API
// across origins (e.g. localhost:5173 during dev) without bypassing auth.
func withAdminCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// registerAdminAPI mounts the protected JSON API under /api/admin/ for dashboards,
// plus the public managed-access request workflow under /api/public/access-request.
func registerAdminAPI(mux *http.ServeMux, reg *registry.Registry, st store.Store, domainRoot, adminToken string) {
	queue := access.NewAccessQueue()
	apiMux := http.NewServeMux()

	// GET /api/admin/status — summary counts & server capabilities
	apiMux.HandleFunc("/api/admin/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		active, grace := 0, 0
		if reg != nil {
			for _, t := range reg.List() {
				if t.State == registry.StateActive {
					active++
				} else if t.State == registry.StateGracePeriod {
					grace++
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":            "ok",
			"domain_root":       domainRoot,
			"active_tunnels":    active,
			"grace_tunnels":     grace,
			"total_tunnels":     active + grace,
			"token_api_enabled": st != nil,
		})
	})

	// GET /api/admin/tunnels — list online & reconnecting tunnels (no secrets!)
	apiMux.HandleFunc("/api/admin/tunnels", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		items := make([]tunnelListItem, 0)
		if reg != nil {
			for _, t := range reg.List() {
				publicURL := ""
				if domainRoot != "" {
					publicURL = "https://" + t.Subdomain + "." + domainRoot
				}
				items = append(items, tunnelListItem{
					Subdomain:        t.Subdomain,
					PublicURL:        publicURL,
					State:            t.State,
					ClientAddr:       t.ClientAddr,
					CreatedAt:        t.CreatedAt,
					GraceExpiry:      t.GraceExpiry,
					BasicAuthEnabled: t.BasicAuthEnabled,
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tunnels": items})
	})

	// GET /api/admin/tokens (list metadata) & POST /api/admin/tokens (issue new key)
	apiMux.HandleFunc("/api/admin/tokens", func(w http.ResponseWriter, r *http.Request) {
		if st == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "token store not configured")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		switch r.Method {
		case http.MethodGet:
			lister, ok := st.(store.TokenLister)
			if !ok {
				writeJSONError(w, http.StatusNotImplemented, "token listing not supported by active store")
				return
			}
			tokens, err := lister.ListTokens(ctx)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "failed to list tokens")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"tokens": tokens})

		case http.MethodPost:
			var req struct {
				Email string `json:"email"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
				return
			}
			email := strings.TrimSpace(req.Email)
			if email == "" || !strings.Contains(email, "@") {
				writeJSONError(w, http.StatusBadRequest, "valid email is required")
				return
			}
			rawToken, userID, err := st.CreateUserAndToken(ctx, email)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "failed to create token")
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{
				"user_id": userID,
				"email":   email,
				"token":   rawToken,
				"note":    "Save this token now; only its SHA-256 hash is stored.",
			})

		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})

	// DELETE /api/admin/tokens/{id} OR POST /api/admin/tokens/{id}/revoke
	apiMux.HandleFunc("/api/admin/tokens/", func(w http.ResponseWriter, r *http.Request) {
		if st == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "token store not configured")
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/admin/tokens/")
		var idStr string
		switch {
		case r.Method == http.MethodDelete:
			idStr = strings.TrimSuffix(path, "/")
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/revoke"):
			idStr = strings.TrimSuffix(path, "/revoke")
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "use DELETE /api/admin/tokens/{id} or POST /api/admin/tokens/{id}/revoke")
			return
		}

		tokenID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || tokenID <= 0 {
			writeJSONError(w, http.StatusBadRequest, "invalid token id")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := st.RevokeToken(ctx, tokenID); err != nil {
			if errors.Is(err, store.ErrInvalidToken) {
				writeJSONError(w, http.StatusNotFound, "token not found or already revoked")
				return
			}
			writeJSONError(w, http.StatusInternalServerError, "failed to revoke token")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"revoked": true,
			"id":      tokenID,
		})
	})

	// GET /api/admin/access-requests — list all pending, approved, and rejected requests
	apiMux.HandleFunc("/api/admin/access-requests", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"requests": queue.List(),
		})
	})

	// POST /api/admin/access-requests/{id}/approve OR /reject — admin approval gate
	apiMux.HandleFunc("/api/admin/access-requests/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/admin/access-requests/")
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) != 2 {
			writeJSONError(w, http.StatusBadRequest, "use /api/admin/access-requests/{id}/approve or /reject")
			return
		}
		reqID, action := parts[0], parts[1]

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		switch action {
		case "approve":
			approved, err := queue.Approve(ctx, reqID, st)
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, access.ErrRequestNotFound) {
					status = http.StatusNotFound
				} else if errors.Is(err, access.ErrAlreadyDecided) {
					status = http.StatusConflict
				}
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":  "approved",
				"request": approved,
			})
		case "reject":
			var body struct {
				Reason string `json:"reason"`
			}
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
			rejected, err := queue.Reject(reqID, body.Reason)
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, access.ErrRequestNotFound) {
					status = http.StatusNotFound
				} else if errors.Is(err, access.ErrAlreadyDecided) {
					status = http.StatusConflict
				}
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":  "rejected",
				"request": rejected,
			})
		default:
			writeJSONError(w, http.StatusBadRequest, "unknown action; expected approve or reject")
		}
	})

	// Public Flow 1 routes (no ADMIN_TOKEN required, protected by per-IP rate limiter + queue cap):
	// 1. POST /api/public/access-request -> submit unique username + email for admin approval
	// 2. GET  /api/public/access-request/{id}?secret=... -> check PENDING/APPROVED/REJECTED status
	publicLimiter := limiter.NewRateLimiter(5.0, 0.2) // burst 5 requests per IP, refill 1 every 5s
	publicMux := http.NewServeMux()
	publicMux.HandleFunc("/api/public/access-request", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		clientIP, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			clientIP = r.RemoteAddr
		}
		if !publicLimiter.AllowKey(clientIP) {
			w.Header().Set("Retry-After", "5")
			writeJSONError(w, http.StatusTooManyRequests, "too many access requests from this IP, try again shortly")
			return
		}
		var body struct {
			Username string `json:"username"`
			Email    string `json:"email"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		req, secret, err := queue.Submit(body.Username, body.Email)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, access.ErrUsernameTaken) {
				status = http.StatusConflict
			} else if errors.Is(err, access.ErrQueueFull) {
				status = http.StatusServiceUnavailable
			}
			writeJSONError(w, status, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"request_id":  req.ID,
			"username":    req.Username,
			"status":      req.Status,
			"poll_secret": secret,
			"message":     "Access request submitted. Waiting for server admin approval.",
		})
	})

	publicMux.HandleFunc("/api/public/access-request/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		reqID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/public/access-request/"), "/")
		secret := r.URL.Query().Get("secret")
		if reqID == "" || secret == "" {
			writeJSONError(w, http.StatusBadRequest, "request id and secret query param are required")
			return
		}
		res, err := queue.CheckStatus(reqID, secret)
		if err != nil {
			status := http.StatusNotFound
			if errors.Is(err, access.ErrInvalidSecret) {
				status = http.StatusForbidden
			}
			writeJSONError(w, status, err.Error())
			return
		}
		payload := map[string]any{
			"request_id":  res.ID,
			"username":    res.Username,
			"status":      res.Status,
			"reason":      res.Reason,
			"domain_root": domainRoot,
		}
		if res.Token != "" {
			payload["token"] = res.Token
		}
		writeJSON(w, http.StatusOK, payload)
	})

	mux.Handle("/api/public/", withAdminCORS(publicMux))
	mux.Handle("/api/admin/", withAdminCORS(requireBearerToken(adminToken, apiMux)))
}
