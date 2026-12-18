# 📅 Day 15 — Control-Plane TLS, Docker Stack, Wildcard HTTPS (Caddy), Multi-OS Releases & Live Cloud VPS Launch (Odin Project Style)

> **Rule**: Hum code direct inject nahi karenge. Hum batayenge KYA likhna hai, KIS file mein, KAUNSA function, KAUNSA concept pehle samjho. Har ek function tum khud likhoge.
>
> **Apoorv (Server & Cloud Infra)** = 🔵 | **Gaurav (Client TLS & Releases)** = 🟢 | **Both** = ⚪

---

## 🗺️ Day 15 Overview: Grand Finale — Shipping to the Public Internet

By Day 14, our system handles WebSockets, Host rewriting, Basic Auth, Postgres SHA-256 auth, subdomain ownership, SSE live inspector, `tunnel http 3000` Cobra CLI, and **1,000+ concurrent streams with zero leaks**.

Today is **Launch Day**: we wrap everything in production armor and deploy it to a real cloud VPS with a real domain!

### The Final 3 Missing Production Pieces:
1. **Wildcard HTTPS (`https://*.mytunnel.dev`) for Public Visitors:**
   Webhooks (Stripe, Razorpay, GitHub) REFUSE plain `http://` URLs. Visitors need green-padlock HTTPS across *every* dynamic subdomain.
2. **Encrypted Control Plane (`:9000` over TLS — `PROBLEM_STATEMENT.md §12`):**
   Remember: Caddy only terminates HTTPS on port `443 -> 8080`! What about the control connection on `:9000` where laptops send API tokens (`HelloMessage`) and tunnel traffic? Without TLS on `:9000`, tokens & visitor payloads cross public Wi-Fi in plaintext TCP! Today we encrypt `:9000` too!
3. **Zero-Friction Packaging & Cloud Stack:**
   - Multi-stage Docker server image (`~15–20 MB`, matching `go.mod`'s Go version `1.26`).
   - 4-service `docker-compose.yml` (`tunneld`, `postgres`, `caddy`, `prometheus`) with healthchecks and persistent volumes.
   - Cross-compiled `tunnel` client binaries for Windows, macOS (Apple Silicon + Intel), and Linux.

```text
[ Public Browser / Stripe Webhook ]        [ Developer Laptop (tunnel http 3000) ]
                 │                                          │
                 ▼ HTTPS (:443)                             │ Encrypted Control TLS (:9000)
┌─────────────────────────────────┐                         │
│ CADDY CONTAINER (Apoorv 🔵)     │                         │
│ • DNS-01 Wildcard SSL           │                         │
│ • Terminates TLS (*.tunnel.dev) │                         │
│ • Proxies HTTP + WebSocket      │                         │
└────────────────┬────────────────┘                         │
                 │ HTTP (:8080 internal)                    ▼
                 └────────────────────────► ┌──────────────────────────────────┐
                                            │ GO TUNNEL SERVER (Apoorv 🔵)     │
                                            │ • TLS / TCP Listener (:9000)     │
                                            │ • Public Proxy (:8080)           │
                                            │ • Admin/Metrics/pprof (:9090)    │
                                            └──────────┬─────────────┬─────────┘
                                                       │             │
                                          ┌────────────▼───┐   ┌─────▼──────────┐
                                          │ POSTGRES DB    │   │ PROMETHEUS     │
                                          │ (Hashed Auth & │   │ Scrapes :9090  │
                                          │  Sessions)     │   │ every 15s      │
                                          └────────────────┘   └────────────────┘
```

---

## 🔵 Step 1: Concept — Wildcard TLS (`DNS-01`), Control-Plane TLS & Container Hygiene (Apoorv — 20 min)

### 🧠 Why Wildcard Certs Need `DNS-01` Challenge:
- Standard Let's Encrypt **HTTP-01** verifies a single domain (`example.com`) by fetching a file over HTTP.
- It **cannot** verify `*.tunnel.dev` (infinite dynamic subdomains)!
- With **DNS-01**, Caddy calls your DNS provider's API (Cloudflare), temporarily writes a `_acme-challenge.tunnel.dev` TXT record, proves ownership to Let's Encrypt, deletes the record, and gets a **Wildcard SSL Cert (`*.tunnel.dev`)**!
- Even better: **Port `:9000` can reuse the cert** (or Caddy Layer-4 / dedicated TLS listener on `tunneld`) so client-to-server Yamux tunnels are ALSO encrypted end-to-end!

---

## 🔵 Step 2: Optional Control-Plane TLS Listener on `:9000` (Apoorv — 35 min)

### Files: `internal/server/listener.go`, `internal/config/server_config.go`, `cmd/server/main.go`

Look at `PROBLEM_STATEMENT.md §12`: *"Control connection over TLS; tokens never logged in plaintext."*

**What to add to Server:**
1. Config flags/env vars:
   - `-tls-cert` (`TUNNEL_TLS_CERT`)
   - `-tls-key` (`TUNNEL_TLS_KEY`)
2. In `StartListener`:
   - If both `tlsCert` and `tlsKey` are non-empty:
     - Load cert with `tls.LoadX509KeyPair(certFile, keyFile)`.
     - Configure `MinVersion: tls.VersionTLS12` (or `VersionTLS13`).
     - Wrap listener via `tls.NewListener(baseListener, tlsCfg)`!
   - If empty (local dev without certs): fall back cleanly to raw TCP listener (`lc.Listen`) with a `slog.Warn` reminder!
3. Why this design is clean: Yamux doesn't care whether `conn` is `*net.TCPConn` or `*tls.Conn`—both implement `net.Conn`!

---

## 🔵 Step 3: Multi-Stage `Dockerfile.server` & Caddy Wildcard Proxy (Apoorv — 45 min)

### 3A. `Dockerfile.server`
*(Critical check: look at `go.mod` line 3 — this repo targets `go 1.26.x`, so match the builder base image to `golang:1.26-alpine`!)*
- **Stage 1 (`builder`)**:
  - `FROM golang:1.26-alpine AS builder`
  - Copy `go.mod` & `go.sum` first $\rightarrow$ `RUN go mod download` (maximizes Docker layer caching!).
  - Copy source $\rightarrow$ `CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/tunneld ./cmd/server` (also optionally build `/app/tunnel-admin ./cmd/tunnel-admin` into the same image!).
- **Stage 2 (`alpine:3.21`)**:
  - Install `ca-certificates` + `tzdata`.
  - Run as **non-root user** (`adduser -D -H tunnel`) for container security!
  - `HEALTHCHECK` calling `/healthz` on `:9090`.
  - Verify final image size is **< 25 MB**!

### 3B. `deploy/caddy/Dockerfile.caddy` & `deploy/caddy/Caddyfile`
- Build custom Caddy with Cloudflare DNS plugin via `xcaddy build --with github.com/caddy-dns/cloudflare`.
- Configure `Caddyfile`:
  - Listener block `*.{$TUNNEL_DOMAIN}` using `tls { dns cloudflare {$CLOUDFLARE_API_TOKEN} }`.
  - `reverse_proxy tunneld:8080` forwarding `Host`, `X-Real-IP`, `X-Forwarded-Proto`, and ensuring **WebSockets + HTTP streaming** (`flush_interval -1`) work transparently!

### 3C. `deploy/prometheus.yml`
Configure Prometheus scrape job targeting `tunneld:9090` every 10s so Grafana/Prometheus UI immediately visualizes `tunnel_active_tunnels`, `tunnel_active_streams`, `tunnel_requests_total`, and `tunnel_request_duration_seconds`!

---

## 🔵 Step 4: Full Production 4-Service `docker-compose.yml` (Apoorv — 35 min)

### Files: `docker-compose.yml` & `.env.example`

Wire **4 containers** on an isolated Docker bridge network (`tunnel-net`):
1. **`postgres` (`postgres:16-alpine`)**:
   - Persistent volume `pg_data:/var/lib/postgresql/data`.
   - Mount `./migrations/001_init.sql:/docker-entrypoint-initdb.d/001_init.sql:ro` so fresh deployments auto-create all tables on first boot!
   - `healthcheck`: `pg_isready -U ${POSTGRES_USER} -d ${POSTGRES_DB}`!
2. **`tunneld` (our server)**:
   - `depends_on: postgres: condition: service_healthy`.
   - Exposes `"9000:9000"` publicly; keeps `8080` internal (`expose: ["8080"]`) so public HTTP goes exclusively through Caddy HTTPS; optionally bind `9090` to `127.0.0.1:9090:9090` (localhost-only admin access via SSH tunnel!).
3. **`caddy` (TLS edge proxy)**:
   - Publishes `"80:80"` and `"443:443"`.
   - Volumes for `Caddyfile`, `caddy_data:/data` (persists SSL certs across restarts so Let's Encrypt rate limits are never hit!), and `caddy_config:/config`.
4. **`prometheus` (`prom/prometheus:latest`)**:
   - Mounts `./deploy/prometheus.yml`, publishes `"127.0.0.1:9091:9090"` safely.

---

## 🟢 Step 5: Client Control-Plane TLS Dialer (`--tls`) (Gaurav — 35 min)

### Files: `internal/client/connector.go`, `cmd/client/cli/http.go`, `internal/config/client_config.go`

When connecting over the public internet to a VPS on `:9000`:
1. Add `--tls` (`bool`, default `false` for local dev, recommended `true` for VPS!) and `--tls-insecure` (optional flag for self-signed staging tests—never default to true!) flags.
2. Add `ConnectWithOptions(addr string, useTLS bool, insecureSkipVerify bool) (net.Conn, error)` in `internal/client/connector.go`:
   - Uses `tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", addr, tlsCfg)` when `useTLS` is true!
   - Uses `net.DialTimeout("tcp", addr, 10*time.Second)` when `useTLS` is false.
   - Notice: adding a 10-second dial timeout also guarantees `Connect()` never hangs forever on dropped packets!
3. Write unit test (`connector_test.go`) starting an in-memory `tls.NewListener` + `httptest`/self-signed cert and proving encrypted client-server handshake works cleanly!

---

## 🟢 Step 6: Multi-Platform Release Build Script & Packaging (Gaurav — 30 min)

### Files: `scripts/build_all.ps1`, `scripts/build_all.sh` (or `Makefile`)

Build standalone zero-dependency binaries injecting version metadata (`-X ...Version=1.0.0 -X ...Commit=...`):
- `bin/tunnel-windows-amd64.exe` (Client) & `bin/tunneld-windows-amd64.exe` (Server)
- `bin/tunnel-linux-amd64` & `bin/tunneld-linux-amd64`
- `bin/tunnel-linux-arm64` (AWS Graviton / Raspberry Pi)
- `bin/tunnel-darwin-arm64` (Mac M1/M2/M3/M4)
- `bin/tunnel-darwin-amd64` (Intel Mac)

Also verify checksum generation (`SHA256SUMS`) and ensure `go test ./...` runs cleanly before packaging!

---

## ⚪ Step 7: VPS Deployment Runbook (`DEPLOYMENT.md`), `README.md` & Grand Acceptance Test (Both — 60 min)

### 7A. Author `DEPLOYMENT.md` & Update `README.md`
Include copy-pasteable commands for:
1. Cloudflare DNS records (`A` root + wildcard `*.tunnel.dev` with Proxied OFF for full WebSocket + ACME DNS-01 compatibility, plus scoped `Zone:DNS:Edit` API token).
2. Ubuntu VPS firewall (`ufw allow 22,80,443,9000/tcp`).
3. Booting stack (`docker compose up -d --build`) + generating user API tokens via `docker compose exec tunneld /app/tunnel-admin create-user ...`.
4. Connecting laptop client (`tunnel http 3000 --name demo --tls`) & troubleshooting checklist (DNS propagation, firewall ports, self-signed vs ACME staging).
5. Polished root `README.md` showcasing architecture diagram, quickstart, CLI reference, inspector screenshot/description, and benchmark numbers from Day 14!

### 7B. 🏆 Final End-Term Verification Checklist (Must All Pass!)
Run through every single scenario from `PROBLEM_STATEMENT.md` end-to-end on the deployed VPS (or local Docker stack):
- [ ] **Public HTTPS & Green Padlock**: `https://demo.yourdomain.com` loads over HTTPS with valid cert (`443 -> Caddy -> 8080`).
- [ ] **Encrypted Control Tunnel**: Client connects via `--tls` to `:9000` using a Postgres SHA-256 hashed API token (server logs contain ZERO plaintext token!).
- [ ] **Subdomain Ownership Security**: Different user token requesting `demo` gets rejected cleanly without overwriting owner's tunnel.
- [ ] **Real Web App + WebSocket HMR + Basic Auth**: React/Vite app loads (`200 OK`, no host-header 403), HMR updates live over WebSocket, `--basic-auth` prompts `401` properly.
- [ ] **Live SSE Inspector & Replay (`:4040`)**: Send POST webhook payload via `curl` / Stripe CLI $\rightarrow$ appears instantaneously on `localhost:4040` without refresh $\rightarrow$ click **Replay** $\rightarrow$ `X-GoNgrok-Replayed: true` hits local app!
- [ ] **High Concurrency & Observability**: `tunneld:9090/metrics` increments counters/histograms; protected `/debug/pprof/` works with admin token; 1,000-stream stress test passes cleanly with `go test -race ./...`.
- [ ] **Persistence & Graceful Drain**: Run `docker compose restart tunneld` while tunnel ran $\rightarrow$ Postgres retains users/tokens/subdomains/sessions, client auto-reconnects seamlessly, and in-flight requests drain cleanly!
