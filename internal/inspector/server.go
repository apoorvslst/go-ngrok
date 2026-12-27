package inspector

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/apoorvslst/go-ngrok/internal/provisioner"
)

/*
	Concept: Inspector HTTP Server & Single-Binary UI
	Developer ke laptop par ek local port (e.g. :4040) par web server chalega.
	Yeh provide karta hai:
	1. GET /api/requests: Saare captured requests ka JSON list (newest first).
	2. POST /api/replay?id=xxx: Particular request ID ko localhost:3000 par replay karta hai.
	3. GET /: Ek sleek embedded single-file dashboard UI jo browser mein open hoti hai!
*/

// Server inspector web dashboard aur REST API serve karta hai.
type Server struct {
	storage         *RingBuffer
	localTargetAddr string
	listenAddr      string
	httpServer      *http.Server
	configPath      string
	provService     *provisioner.Service
	httpClient      *http.Client
}

// NewServer inspector web service initialize karta hai.
func NewServer(listenAddr string, storage *RingBuffer, localTargetAddr string) *Server {
	return &Server{
		storage:         storage,
		localTargetAddr: localTargetAddr,
		listenAddr:      listenAddr,
	}
}

// Handler returns the http.Handler for the inspector routes (useful for testing).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// 1. REST API: Return captured requests JSON
	mux.HandleFunc("/api/requests", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		records := s.storage.GetAll()
		if records == nil {
			records = []*RequestRecord{} // Ensure valid empty array [] instead of null in JSON
		}
		_ = json.NewEncoder(w).Encode(records)
	})

	// 2. REST API: Replay a request by ID
	mux.HandleFunc("/api/replay", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "Missing 'id' query parameter", http.StatusBadRequest)
			return
		}

		record, ok := s.storage.GetByID(id)
		if !ok {
			http.Error(w, "Request ID not found in history", http.StatusNotFound)
			return
		}

		resp, duration, err := ReplayRequest(record, s.localTargetAddr)
		if err != nil {
			slog.Error("replay failed", "id", id, "err", err)
			http.Error(w, fmt.Sprintf("Replay error: %v", err), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		slog.Info("request replayed successfully", "id", id, "status", resp.StatusCode, "duration_ms", duration)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "ok",
			"status_code": resp.StatusCode,
			"duration_ms": duration,
		})
	})

	// 3. Dual-Mode Control Plane APIs (Self-Hosted BYOC Provisioner + Managed Access Requests)
	s.registerDualModeRoutes(mux)

	// 4. Embedded Vanilla Dashboard HTML
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(DashboardHTML))
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// Start launches the inspector UI server.
func (s *Server) Start() error {
	s.httpServer = &http.Server{
		Addr:    s.listenAddr,
		Handler: s.Handler(),
	}

	slog.Info("inspector web interface live", "url", "http://localhost"+s.listenAddr)
	return s.httpServer.ListenAndServe()
}

// Close gracefully stops the inspector server.
func (s *Server) Close() error {
	if s.httpServer != nil {
		return s.httpServer.Close()
	}
	return nil
}

// DashboardHTML provides the single-file dual-mode web dashboard (Self-Hosted BYOC + Managed Toggle + Traffic Inspector).
const DashboardHTML = `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>GoNgrok Traffic Inspector</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #0d1117; color: #c9d1d9; margin: 0; padding: 20px; }
        .topbar { display: flex; justify-content: space-between; align-items: center; border-bottom: 1px solid #30363d; padding-bottom: 12px; margin-bottom: 18px; gap: 16px; flex-wrap: wrap; }
        h1 { color: #58a6ff; font-size: 20px; margin: 0; }
        .mode-toggle { display: flex; align-items: center; background: #161b22; border: 1px solid #30363d; border-radius: 8px; padding: 4px; gap: 4px; }
        .mode-btn { background: transparent; color: #8b949e; border: none; padding: 6px 14px; border-radius: 6px; cursor: pointer; font-size: 13px; font-weight: 600; transition: 0.15s; }
        .mode-btn.active { background: #1f6feb; color: #ffffff; }
        .panel { background: #161b22; border: 1px solid #30363d; border-radius: 8px; padding: 16px; margin-bottom: 20px; }
        .panel h2 { margin: 0 0 8px 0; font-size: 16px; color: #f0f6fc; }
        .panel p { margin: 0 0 12px 0; font-size: 13px; color: #8b949e; }
        .form-row { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; margin-bottom: 10px; }
        input, select { background: #0d1117; color: #c9d1d9; border: 1px solid #30363d; border-radius: 6px; padding: 8px 10px; font-size: 13px; min-width: 200px; }
        .primary-btn { background: #238636; color: white; border: none; padding: 8px 14px; border-radius: 6px; cursor: pointer; font-size: 13px; font-weight: 600; }
        .primary-btn:hover { background: #2ea043; }
        .secondary-btn { background: #21262d; color: #c9d1d9; border: 1px solid #30363d; padding: 7px 12px; border-radius: 6px; cursor: pointer; font-size: 12px; }
        .key-box { background: #0d1117; border: 1px solid #30363d; border-radius: 6px; padding: 12px; margin-top: 12px; font-size: 13px; }
        .key-line { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: 6px 0; }
        code { background: #21262d; padding: 3px 7px; border-radius: 4px; color: #79c0ff; font-size: 12px; word-break: break-all; }
        .pill { display: inline-block; padding: 2px 8px; border-radius: 12px; font-size: 11px; font-weight: 700; }
        .pill-pending { background: #9e6a03; color: #fff; }
        .pill-approved { background: #238636; color: #fff; }
        .pill-rejected { background: #da3633; color: #fff; }
        .hidden { display: none; }
        .toolbar { display: flex; justify-content: space-between; align-items: center; margin-bottom: 10px; }
        table { width: 100%; border-collapse: collapse; margin-top: 8px; background: #161b22; border-radius: 6px; overflow: hidden; }
        th, td { padding: 12px; text-align: left; border-bottom: 1px solid #30363d; font-size: 14px; }
        th { background: #21262d; color: #8b949e; }
        .method { padding: 3px 8px; border-radius: 4px; font-weight: bold; font-size: 12px; }
        .POST { background: #238636; color: white; }
        .GET { background: #1f6feb; color: white; }
        .PUT { background: #d29922; color: white; }
        .DELETE { background: #da3633; color: white; }
        .replay-btn { background: #8957e5; color: white; border: none; padding: 6px 12px; border-radius: 4px; cursor: pointer; font-size: 12px; transition: 0.2s; }
        .replay-btn:hover { background: #a371f7; }
        pre { background: #0d1117; padding: 8px; border-radius: 4px; font-size: 12px; max-height: 110px; overflow: auto; margin: 0; }
        .status-badge { padding: 2px 6px; border-radius: 4px; font-weight: bold; font-size: 11px; }
        .s2xx { background: #238636; color: white; }
        .s4xx { background: #d29922; color: white; }
        .s5xx { background: #da3633; color: white; }
    </style>
</head>
<body>
    <div class="topbar">
        <h1>GoNgrok Traffic Inspector & Control Plane (:4040)</h1>
        <div class="mode-toggle" title="Switch between your own cloud (default) and our managed servers">
            <button id="btn-self-hosted" class="mode-btn active" onclick="switchMode('self_hosted')">Self-Hosted (BYOC)</button>
            <button id="btn-managed" class="mode-btn" onclick="switchMode('managed')">Our Servers</button>
        </div>
    </div>

    <!-- Flow 2: Default Self-Hosted BYOC Panel -->
    <div id="panel-self-hosted" class="panel">
        <h2>Self-Hosted Mode (Default - Bring Your Own Cloud)</h2>
        <p>Enter your own Cloud API Key (never saved to disk) or existing VM IP. Your dedicated tunneld server spins up on your infra, and your Tunnel API Key appears right here.</p>
        <div class="form-row">
            <select id="sh-provider" onchange="toggleProviderInputs()">
                <option value="digitalocean">DigitalOcean (Cloud API Key)</option>
                <option value="custom-vps">Existing Free VM (Azure / Oracle IP)</option>
                <option value="demo">Local Demo Simulation (Zero Cost)</option>
            </select>
            <input id="sh-cloud-key" type="password" placeholder="Cloud API Key (e.g. dop_v1_...)" />
            <input id="sh-custom-ip" type="text" placeholder="VM Public IP (e.g. 20.1.2.3)" class="hidden" />
            <input id="sh-custom-domain" type="text" placeholder="Custom Domain (optional, e.g. rahul.dev)" />
            <input id="sh-region" type="text" value="blr1" placeholder="Region (blr1)" style="min-width: 90px; width: 90px;" />
            <button class="primary-btn" onclick="provisionSelfHosted()">Deploy My Tunnel Server</button>
        </div>
        <div id="sh-result" class="key-box hidden"></div>
    </div>

    <!-- Flow 1: Managed Mode (Our Servers with Manual Admin Approval) -->
    <div id="panel-managed" class="panel hidden">
        <h2>Our Servers Mode (Managed Ngrok-Style Access)</h2>
        <p>Create an account with a unique username and request access. Once our server admin approves your username, your Tunnel API Key will appear here automatically.</p>
        <div class="form-row">
            <input id="mg-username" type="text" placeholder="Unique username (e.g. rahul)" />
            <input id="mg-email" type="email" placeholder="Email (e.g. rahul@dev.io)" />
            <input id="mg-admin-url" type="text" value="http://localhost:9090" placeholder="Managed Server API URL" />
            <button class="primary-btn" onclick="requestManagedAccess()">Request Access to Our Servers</button>
            <button class="secondary-btn" onclick="checkManagedStatus()">Check Approval Status</button>
        </div>
        <div id="mg-result" class="key-box hidden"></div>
    </div>

    <div class="toolbar">
        <h2 style="margin:0; font-size:16px; color:#f0f6fc;">Live Captured Traffic & Webhook Replay</h2>
        <button class="secondary-btn" onclick="loadRequests()">Refresh Traffic</button>
    </div>
    <table>
        <thead>
            <tr>
                <th>Time</th>
                <th>Method</th>
                <th>Path</th>
                <th>Status</th>
                <th>Headers</th>
                <th>Body</th>
                <th>Action</th>
            </tr>
        </thead>
        <tbody id="table-body">
            <tr><td colspan="7">Loading traffic...</td></tr>
        </tbody>
    </table>

    <script>
        function copyText(text) {
            navigator.clipboard.writeText(text).then(() => alert('Copied to clipboard!'));
        }

        function toggleProviderInputs() {
            const p = document.getElementById('sh-provider').value;
            document.getElementById('sh-cloud-key').classList.toggle('hidden', p === 'custom-vps');
            document.getElementById('sh-custom-ip').classList.toggle('hidden', p !== 'custom-vps');
            document.getElementById('sh-region').classList.toggle('hidden', p !== 'digitalocean');
        }

        function applyModeUI(mode) {
            const isManaged = mode === 'managed';
            document.getElementById('btn-self-hosted').classList.toggle('active', !isManaged);
            document.getElementById('btn-managed').classList.toggle('active', isManaged);
            document.getElementById('panel-self-hosted').classList.toggle('hidden', isManaged);
            document.getElementById('panel-managed').classList.toggle('hidden', !isManaged);
        }

        async function switchMode(mode) {
            applyModeUI(mode);
            await fetch('/api/mode', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ mode })
            });
            if (mode === 'managed') checkManagedStatus();
        }

        async function loadModeState() {
            try {
                const res = await fetch('/api/mode');
                const data = await res.json();
                applyModeUI(data.mode || 'self_hosted');
                if (data.self_hosted_server && data.self_hosted_token) {
                    renderSelfHostedBox({
                        server_addr: data.self_hosted_server,
                        tunnel_token: data.self_hosted_token,
                        status: 'CONFIGURED'
                    });
                }
                if (data.username) document.getElementById('mg-username').value = data.username;
                if (data.managed_admin_url) document.getElementById('mg-admin-url').value = data.managed_admin_url;
                if (data.mode === 'managed') checkManagedStatus();
            } catch (e) { console.error(e); }
        }

        function renderSelfHostedBox(data) {
            const box = document.getElementById('sh-result');
            box.classList.remove('hidden');
            const scriptBlock = data.setup_script ? '<div style="margin-top:8px;"><strong>VM Bootstrap Script:</strong><pre>' + data.setup_script.replace(/</g, '&lt;') + '</pre></div>' : '';
            box.innerHTML = ` + "`" + `
                <div><span class="pill pill-approved">${data.status || 'READY'}</span> Self-Hosted Tunnel Server</div>
                <div class="key-line"><strong>Server Address:</strong> <code>${data.server_addr}</code></div>
                ${data.domain_root ? '<div class="key-line"><strong>Wildcard Domain:</strong> <code>*.' + data.domain_root + '</code></div>' : ''}
                <div class="key-line"><strong>Your Tunnel API Key:</strong> <code>${data.tunnel_token}</code> <button class="secondary-btn" onclick="copyText('${data.tunnel_token}')">Copy Key</button></div>
                <div class="key-line"><strong>Run Command:</strong> <code>tunnel http 3000 --server ${data.server_addr}</code></div>
                ${scriptBlock}
            ` + "`" + `;
        }

        async function provisionSelfHosted() {
            const provider = document.getElementById('sh-provider').value;
            const cloud_api_key = document.getElementById('sh-cloud-key').value;
            const custom_ip = document.getElementById('sh-custom-ip').value;
            const custom_domain = document.getElementById('sh-custom-domain').value;
            const region = document.getElementById('sh-region').value;

            const box = document.getElementById('sh-result');
            box.classList.remove('hidden');
            box.innerHTML = 'Provisioning your dedicated tunneld server...';

            const res = await fetch('/api/self-hosted/provision', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ provider, cloud_api_key, custom_ip, custom_domain, region })
            });
            const data = await res.json();
            if (!res.ok) {
                box.innerHTML = '<span class="pill pill-rejected">ERROR</span> ' + (data.error || 'Provisioning failed');
                return;
            }
            document.getElementById('sh-cloud-key').value = '';
            renderSelfHostedBox(data);
        }

        async function requestManagedAccess() {
            const username = document.getElementById('mg-username').value;
            const email = document.getElementById('mg-email').value;
            const managed_admin_url = document.getElementById('mg-admin-url').value;
            const box = document.getElementById('mg-result');
            box.classList.remove('hidden');
            box.innerHTML = 'Submitting access request...';

            const res = await fetch('/api/managed/request-access', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ username, email, managed_admin_url })
            });
            const data = await res.json();
            if (!res.ok) {
                box.innerHTML = '<span class="pill pill-rejected">ERROR</span> ' + (data.error || 'Request failed');
                return;
            }
            box.innerHTML = ` + "`" + `
                <div><span class="pill pill-pending">${data.status}</span> Request ID: <code>${data.request_id}</code></div>
                <div class="key-line">Username <code>${data.username}</code> submitted. Waiting for server admin approval.</div>
            ` + "`" + `;
        }

        async function checkManagedStatus() {
            const box = document.getElementById('mg-result');
            const res = await fetch('/api/managed/status');
            const data = await res.json();
            if (data.status === 'NOT_REQUESTED') return;
            box.classList.remove('hidden');
            if (data.status === 'APPROVED') {
                box.innerHTML = ` + "`" + `
                    <div><span class="pill pill-approved">APPROVED</span> Welcome, <code>${data.username}</code>!</div>
                    <div class="key-line"><strong>Your Managed API Key:</strong> <code>${data.token}</code> <button class="secondary-btn" onclick="copyText('${data.token}')">Copy Key</button></div>
                    <div class="key-line"><strong>Saved to ~/.tunnel.yaml!</strong> Run: <code>tunnel http 3000 --subdomain ${data.username}</code></div>
                ` + "`" + `;
            } else if (data.status === 'REJECTED') {
                box.innerHTML = '<span class="pill pill-rejected">REJECTED</span> ' + (data.reason || 'Access denied by server admin.');
            } else {
                box.innerHTML = '<span class="pill pill-pending">PENDING</span> Waiting for admin to approve username <code>' + (data.username || '') + '</code>...';
            }
        }

        async function loadRequests() {
            try {
                const res = await fetch('/api/requests');
                const data = await res.json();
                const tbody = document.getElementById('table-body');
                tbody.innerHTML = '';
                if (!data || data.length === 0) {
                    tbody.innerHTML = '<tr><td colspan="7">No requests captured yet. Hit your tunnel URL!</td></tr>';
                    return;
                }
                data.forEach(req => {
                    const tr = document.createElement('tr');
                    const statusClass = req.status_code >= 500 ? 's5xx' : (req.status_code >= 400 ? 's4xx' : 's2xx');
                    const statusText = req.status_code > 0 ? req.status_code + ' (' + req.duration_ms + 'ms)' : 'pending';
                    tr.innerHTML = ` + "`" + `
                        <td>${new Date(req.timestamp).toLocaleTimeString()}</td>
                        <td><span class="method ${req.method}">${req.method}</span></td>
                        <td>${req.path}</td>
                        <td><span class="status-badge ${statusClass}">${statusText}</span></td>
                        <td><pre>${JSON.stringify(req.headers, null, 2)}</pre></td>
                        <td><pre>${req.request_body || '(empty)'}</pre></td>
                        <td><button class="replay-btn" onclick="replay('${req.id}')">Replay</button></td>
                    ` + "`" + `;
                    tbody.appendChild(tr);
                });
            } catch (e) {
                console.error("Failed to load requests:", e);
            }
        }
        async function replay(id) {
            try {
                const res = await fetch('/api/replay?id=' + id, { method: 'POST' });
                const result = await res.json();
                if (result.status === 'ok') {
                    alert('Replay sent! Status: ' + result.status_code + ' (' + result.duration_ms + 'ms)');
                } else {
                    alert('Replay failed: ' + JSON.stringify(result));
                }
                loadRequests();
            } catch (e) {
                alert('Replay request failed: ' + e);
            }
        }
        loadModeState();
        setInterval(loadRequests, 2000);
        loadRequests();
    </script>
</body>
</html>`
