package inspector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/config"
	"github.com/apoorvslst/go-ngrok/internal/provisioner"
)

// SetConfigPath overrides ~/.tunnel.yaml path (useful in unit tests).
func (s *Server) SetConfigPath(path string) {
	s.configPath = path
	s.provService = provisioner.NewService(path)
}

func (s *Server) resolveConfigPath() (string, error) {
	if s.configPath != "" {
		return s.configPath, nil
	}
	return config.DefaultConfigPath()
}

func (s *Server) getProvisioner() *provisioner.Service {
	if s.provService == nil {
		path, _ := s.resolveConfigPath()
		s.provService = provisioner.NewService(path)
	}
	return s.provService
}

func (s *Server) getHTTPClient() *http.Client {
	if s.httpClient == nil {
		s.httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return s.httpClient
}

func writeJSONResp(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// registerDualModeRoutes wires Flow 1 (Managed Server Access Request) and
// Flow 2 (Self-Hosted BYOC Provisioning) into the local :4040 dashboard server.
func (s *Server) registerDualModeRoutes(mux *http.ServeMux) {
	// 1. GET / POST /api/mode: read or toggle between "self_hosted" (default) and "managed"
	mux.HandleFunc("/api/mode", func(w http.ResponseWriter, r *http.Request) {
		path, err := s.resolveConfigPath()
		if err != nil {
			writeJSONResp(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		switch r.Method {
		case http.MethodGet:
			cfg, err := config.LoadUserConfig(path)
			if err != nil {
				writeJSONResp(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSONResp(w, http.StatusOK, map[string]any{
				"mode":               cfg.ActiveMode(),
				"self_hosted_server": cfg.Server,
				"self_hosted_token":  cfg.AuthToken,
				"username":           cfg.Username,
				"managed_server":     cfg.ManagedServer,
				"managed_admin_url":  cfg.ManagedAdminURL,
				"managed_token":      cfg.ManagedToken,
				"pending_request_id": cfg.PendingRequestID,
			})

		case http.MethodPost:
			var body struct {
				Mode string `json:"mode"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
				writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
				return
			}
			if body.Mode != config.ModeSelfHosted && body.Mode != config.ModeManaged {
				writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": "mode must be 'self_hosted' or 'managed'"})
				return
			}
			cfg, _ := config.LoadUserConfig(path)
			cfg.Mode = body.Mode
			if err := config.SaveUserConfig(path, cfg); err != nil {
				writeJSONResp(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSONResp(w, http.StatusOK, map[string]any{"mode": cfg.ActiveMode()})

		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// 2. POST /api/self-hosted/provision (Flow 2: User enters own Cloud API Key / Custom VPS)
	mux.HandleFunc("/api/self-hosted/provision", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Provider     string `json:"provider"`
			CloudAPIKey  string `json:"cloud_api_key"`
			Region       string `json:"region"`
			CustomIP     string `json:"custom_ip"`
			CustomDomain string `json:"custom_domain"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
			writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
		if body.Provider == "" {
			body.Provider = "digitalocean"
		}

		res, err := s.getProvisioner().DeploySelfHosted(r.Context(), body.Provider, provisioner.ProvisionRequest{
			CloudAPIKey:  body.CloudAPIKey,
			Region:       body.Region,
			CustomIP:     body.CustomIP,
			CustomDomain: body.CustomDomain,
		})
		if err != nil {
			writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSONResp(w, http.StatusCreated, res)
	})

	// 3. POST /api/managed/request-access (Flow 1: User submits unique username to Our Servers for admin approval)
	mux.HandleFunc("/api/managed/request-access", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Username        string `json:"username"`
			Email           string `json:"email"`
			ManagedAdminURL string `json:"managed_admin_url"`
			ManagedServer   string `json:"managed_server"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
		adminURL := strings.TrimRight(strings.TrimSpace(body.ManagedAdminURL), "/")
		if adminURL == "" {
			adminURL = "http://localhost:9090"
		}
		managedSrv := strings.TrimSpace(body.ManagedServer)
		if managedSrv == "" {
			managedSrv = "localhost:9000"
		}

		reqBytes, _ := json.Marshal(map[string]string{
			"username": body.Username,
			"email":    body.Email,
		})
		upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, adminURL+"/api/public/access-request", bytes.NewReader(reqBytes))
		if err != nil {
			writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		upstreamReq.Header.Set("Content-Type", "application/json")

		resp, err := s.getHTTPClient().Do(upstreamReq)
		if err != nil {
			writeJSONResp(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("could not reach managed server at %s: %v", adminURL, err)})
			return
		}
		defer resp.Body.Close()

		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(resp.StatusCode)
			_, _ = w.Write(respBytes)
			return
		}

		var upstreamResp struct {
			RequestID  string `json:"request_id"`
			Username   string `json:"username"`
			Status     string `json:"status"`
			PollSecret string `json:"poll_secret"`
			Message    string `json:"message"`
		}
		if err := json.Unmarshal(respBytes, &upstreamResp); err != nil {
			writeJSONResp(w, http.StatusBadGateway, map[string]string{"error": "invalid response from managed server"})
			return
		}

		if path, err := s.resolveConfigPath(); err == nil {
			cfg, _ := config.LoadUserConfig(path)
			cfg.Mode = config.ModeManaged
			cfg.Username = upstreamResp.Username
			cfg.ManagedAdminURL = adminURL
			cfg.ManagedServer = managedSrv
			cfg.PendingRequestID = upstreamResp.RequestID
			cfg.PendingPollSecret = upstreamResp.PollSecret
			_ = config.SaveUserConfig(path, cfg)
		}

		writeJSONResp(w, http.StatusAccepted, map[string]any{
			"request_id": upstreamResp.RequestID,
			"username":   upstreamResp.Username,
			"status":     upstreamResp.Status,
			"message":    upstreamResp.Message,
		})
	})

	// 4. GET /api/managed/status: polls Our Server; once approved by Admin, auto-saves tun_live_... token!
	mux.HandleFunc("/api/managed/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		path, err := s.resolveConfigPath()
		if err != nil {
			writeJSONResp(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		cfg, err := config.LoadUserConfig(path)
		if err != nil {
			writeJSONResp(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if cfg.PendingRequestID == "" || cfg.PendingPollSecret == "" {
			if cfg.ManagedToken != "" {
				writeJSONResp(w, http.StatusOK, map[string]any{
					"status":   "APPROVED",
					"username": cfg.Username,
					"server":   cfg.ManagedServer,
					"token":    cfg.ManagedToken,
				})
				return
			}
			writeJSONResp(w, http.StatusOK, map[string]any{"status": "NOT_REQUESTED"})
			return
		}

		pollURL := fmt.Sprintf("%s/api/public/access-request/%s?secret=%s",
			strings.TrimRight(cfg.ManagedAdminURL, "/"), cfg.PendingRequestID, cfg.PendingPollSecret)
		upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, pollURL, nil)
		if err != nil {
			writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		resp, err := s.getHTTPClient().Do(upstreamReq)
		if err != nil {
			writeJSONResp(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		defer resp.Body.Close()

		var statusResp struct {
			RequestID  string `json:"request_id"`
			Username   string `json:"username"`
			Status     string `json:"status"`
			Reason     string `json:"reason"`
			Token      string `json:"token"`
			DomainRoot string `json:"domain_root"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&statusResp); err != nil {
			writeJSONResp(w, http.StatusBadGateway, map[string]string{"error": "invalid status response"})
			return
		}

		// Once approved by Admin, persist the issued API key locally into ~/.tunnel.yaml!
		if statusResp.Status == "APPROVED" && statusResp.Token != "" {
			cfg.Mode = config.ModeManaged
			cfg.ManagedToken = statusResp.Token
			cfg.PendingRequestID = ""
			cfg.PendingPollSecret = ""
			_ = config.SaveUserConfig(path, cfg)
		}

		writeJSONResp(w, http.StatusOK, map[string]any{
			"status":      statusResp.Status,
			"username":    statusResp.Username,
			"reason":      statusResp.Reason,
			"token":       statusResp.Token,
			"server":      cfg.ManagedServer,
			"domain_root": statusResp.DomainRoot,
		})
	})

	// 5. POST /api/relay-webhook: Interactive Webhook Relay & Modify-Replay tool.
	// Fires a custom or preset webhook payload directly to the local app, captures it
	// into the RingBuffer, and returns status code, latency, and response body preview.
	mux.HandleFunc("/api/relay-webhook", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Method  string            `json:"method"`
			Path    string            `json:"path"`
			Headers map[string]string `json:"headers"`
			Body    string            `json:"body"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024*1024)).Decode(&body); err != nil {
			writeJSONResp(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
			return
		}
		if body.Method == "" {
			body.Method = http.MethodPost
		}
		if body.Path == "" {
			body.Path = "/webhook"
		}
		if !strings.HasPrefix(body.Path, "/") {
			body.Path = "/" + body.Path
		}
		if body.Headers == nil {
			body.Headers = map[string]string{"Content-Type": "application/json"}
		}

		record := &RequestRecord{
			ID:          GenerateID(),
			Timestamp:   time.Now(),
			Method:      strings.ToUpper(body.Method),
			Path:        body.Path,
			URL:         body.Path,
			Headers:     body.Headers,
			RequestBody: body.Body,
			BodyLength:  int64(len(body.Body)),
		}
		s.storage.Add(record)

		resp, duration, err := ReplayRequest(record, s.localTargetAddr)
		if err != nil {
			record.StatusCode = http.StatusBadGateway
			record.DurationMs = duration
			record.ResponseBody = err.Error()
			writeJSONResp(w, http.StatusOK, map[string]any{
				"status":        "target_unreachable",
				"id":            record.ID,
				"status_code":   http.StatusBadGateway,
				"duration_ms":   duration,
				"response_body": err.Error(),
				"note":          "Captured in RingBuffer. Start a local app on " + s.localTargetAddr + " to receive 200 OK.",
			})
			return
		}
		defer resp.Body.Close()

		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		record.StatusCode = resp.StatusCode
		record.DurationMs = duration
		record.ResponseBody = string(respBytes)

		writeJSONResp(w, http.StatusOK, map[string]any{
			"status":        "ok",
			"id":            record.ID,
			"status_code":   resp.StatusCode,
			"duration_ms":   duration,
			"response_body": record.ResponseBody,
		})
	})
}
