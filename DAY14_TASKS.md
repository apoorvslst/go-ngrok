# 📅 Day 14 — Cobra CLI (`tunnel http 3000`), Config Cascading, 1000-Stream Stress Test & `pprof` Leak Audit (Odin Project Style)

> **Rule**: Hum code direct inject nahi karenge. Hum batayenge KYA likhna hai, KIS file mein, KAUNSA function, KAUNSA concept pehle samjho. Har ek function tum khud likhoge.
>
> **Apoorv (Server & Scaling)** = 🔵 | **Gaurav (Client CLI & Live UI)** = 🟢 | **Both** = ⚪

---

## 🗺️ Day 14 Overview: Ergonomics + 1,000+ Concurrent Stream Proof

Check our `PROBLEM_STATEMENT.md` Goals & Non-Functional Targets:
1. **"A developer runs one CLI command: `tunnel http 3000`"** (Cobra CLI — `PROBLEM_STATEMENT.md §3, §15`).
2. **"Many concurrent visitors per tunnel (target: 1000+ concurrent streams per tunnel in load tests)"** (`§4`).
3. **"Clean with `go test -race` and profileable with `pprof`"** (`§9`).

### Hidden Bugs & Bottlenecks Waiting in Our Codebase Right Now:
Before running 1,000 concurrent streams, notice TWO critical production scaling traps hiding in Day 8 code:
1. **Hardcoded `100` Semaphore & Rate Limiter Cap in `proxy.go`**:
   - Right now `GetTunnelSemaphore(subdomain, 100)` caps every tunnel at 100 streams, and `defaultRateLimiter` caps burst at 100 reqs! Under a 1,000-stream stress test, 900 streams instantly fail with `503`/`429`. We must make concurrency limits & rate limits **configurable via flags/env** (e.g. `--max-streams 1500`, `--rate-limit 2000`)!
2. **Unbounded Map Memory Leak in `semaphores` & `RateLimiter.buckets`**:
   - Look at `origin/pr/8` `proxy.go` & `rate_limiter.go`: every new random subdomain allocates entries in `semaphores[subdomain]` and `buckets[subdomain]`, and **they are NEVER deleted** when a tunnel expires from grace period! After 100,000 ephemeral tunnels, server RAM leaks forever!
   - Today Apoorv fixes this cleanup hook when `Registry.StartCleaner` evicts expired tunnels!

```text
                       DEVELOPER CLI & SCALE ARCHITECTURE
                                       │
         ┌─────────────────────────────┴──────────────────────────────┐
         ▼                                                            ▼
[ CLIENT: Cobra CLI (Gaurav 🟢) ]                     [ SERVER: Hardened Core (Apoorv 🔵) ]
  $ tunnel http 3000 --name rahul                       $ tunneld --max-streams 1500 --dsn ...
  • Flags > Env > ~/.tunnel.yaml                        • Configurable Semaphore & Limiter
  • Live Ticker Dashboard (RPS, Active, Latency)        • Evicts old semaphores/buckets on expiry!
  • Inspector (:4040) + Replay + SSE                    • Masked Secret Banner (hides token & DSN)
         │                                                            │
         └──────────────────────────► ◄───────────────────────────────┘
                                    │
                                    ▼
             [ 1,000+ Concurrent Streams Benchmark (Both ⚪) ]
             • 1,000 parallel HTTP requests through ONE Yamux TCP conn
             • Zero dropped packets, 0 leaked goroutines in pprof!
             • Clean `go test -race ./...` in Linux container!
```

---

## 🟢 Step 1: Concept — Cobra Subcommands & Config Precedence (Gaurav — 15 min)

### 🧠 Why Cobra Instead of Just `flag.StringVar`?
Standard Go `flag` stops parsing flags the moment it hits a positional argument (`tunnel http 3000 --name rahul` breaks with standard `flag` — `--name` gets ignored after `http`!).
`github.com/spf13/cobra` solves subcommands, shorthand flags (`-t`, `-s`), validation (`ExactArgs(1)`), and rich auto-generated `--help` screens cleanly.

### Config Precedence Pyramid (Highest $\rightarrow$ Lowest):
1. **CLI Flags** (`--token xyz`, `--server myvps:9000`)
2. **Environment Variables** (`TUNNEL_TOKEN`, `TUNNEL_SERVER`)
3. **User Config File** (`~/.tunnel.yaml` — e.g. `tunnel config add-authtoken <token>` saves token permanently just like real `ngrok config add-authtoken`!)
4. **Defaults**

---

## 🟢 Step 2: Build Professional Cobra Client CLI (Gaurav — 65 min)

### Install dependency:
```bash
go get github.com/spf13/cobra
```

### Files:
- `cmd/client/main.go` — clean entrypoint calling `cli.Execute()`
- `cmd/client/cli/root.go` — root `tunnel` command
- `cmd/client/cli/http.go` — `tunnel http <port>` subcommand
- `cmd/client/cli/config.go` — `tunnel config add-authtoken <token>` & `tunnel config show` (saves token safely with `0600` file permissions in `~/.tunnel.yaml`!)
- `cmd/client/cli/version.go` — prints Version, Commit SHA, Go Version (`-ldflags` injected on Day 15!)
- `internal/config/client_config.go` — cascading loader (`Flags > Env > YAML > Defaults`)

### CLI Interface Design:
```bash
# Minimal command (uses saved token from ~/.tunnel.yaml, random subdomain!)
tunnel http 3000

# Full flags (matches PROBLEM_STATEMENT.md §8)
tunnel http 5173 --name rahul --token tun_live_xxx --server tunnel.dev:9000 \
  --host-header localhost:5173 --basic-auth demo:pass --inspector :4040
```

**Flags & Alias Support:**
- Accept both `--name` and `--subdomain` (`-n` / `-s`) so any user habit works!
- Accept positional argument: either port number `3000` (auto-expands to `localhost:3000`) OR full `host:port` (e.g. `127.0.0.1:8080`). Validate port range `1..65535`!
- Support `--inspector off` to disable `:4040` cleanly when running headless.

---

## 🟢 Step 3: Live Updating Terminal Dashboard (Gaurav — 40 min)

### File: `internal/client/telemetry/dashboard.go`

Right now `RenderBanner()` prints **once** on handshake when `TotalRequests == 0` and never refreshes live!

**Upgrade `TerminalDashboard`:**
1. Add `Status` (`ONLINE`, `RECONNECTING`, `OFFLINE`) protected cleanly via atomic/mutex.
2. Add `StartLiveLoop(ctx context.Context, refreshInterval time.Duration)`:
   - Runs a periodic ticker (e.g. every 2 seconds OR ANSI screen clear / clean compact status line on state changes + periodic stats dump when running interactively).
   - Displays **real moving metrics**:
     - Public URL $\rightarrow$ Local Target (`https://rahul.tunnel.dev -> http://localhost:3000`)
     - Web Inspector URL (`http://127.0.0.1:4040`)
     - Total Requests, Active Streams, Last Latency (`ms`), Bytes In/Out (formatted cleanly as `B`, `KB`, `MB`!).
3. Ensure test compatibility: keep stdout formatting clean and deterministic for `dashboard_test.go`!

---

## 🔵 Step 4: Server Production CLI, Env Config & Secret Masking (Apoorv — 40 min)

### File: `cmd/server/main.go` & `internal/config/server_config.go`

Upgrade `cmd/server/main.go` from hardcoded constants to clean Flag + Env cascading config:

| CLI Flag | Environment Variable | Default | Purpose |
|---|---|---|---|
| `-control` | `TUNNEL_CONTROL_ADDR` | `:9000` | Control plane port |
| `-public` | `TUNNEL_PUBLIC_ADDR` | `:8080` | Public HTTP listener |
| `-admin` | `TUNNEL_ADMIN_ADDR` | `:9090` | Prometheus, `/healthz`, `pprof` |
| `-domain` | `TUNNEL_DOMAIN` | `tunnel.dev` | Root domain |
| `-dsn` | `TUNNEL_POSTGRES_DSN` | `""` (Memory fallback) | Postgres connection string |
| `-token` | `TUNNEL_STATIC_TOKEN` | `""` (Optional dev fallback) | Fallback token if MemoryStore |
| `-admin-token` | `TUNNEL_ADMIN_TOKEN` | (required for pprof) | Protects `/debug/pprof/` |
| `-max-streams` | `TUNNEL_MAX_STREAMS` | `1000` | Semaphore limit per tunnel |
| `-rate-limit` | `TUNNEL_RATE_LIMIT` | `500` | Requests/sec refill rate |
| `-rate-burst` | `TUNNEL_RATE_BURST` | `1000` | Burst bucket capacity |
| `-grace` | `TUNNEL_GRACE_PERIOD` | `45s` | Subdomain hold timer |

**Startup Banner Security Rule:**
- Print structured startup summary, **strictly masking secrets** (`TUNNEL_POSTGRES_DSN` password and `TUNNEL_ADMIN_TOKEN` printed as `***`, never in plaintext!).

---

## 🔵 Step 5: High-Concurrency Server Tuning & Leak Fixes (Apoorv — 50 min)

### Files: `internal/server/proxy/proxy.go`, `internal/server/limiter/rate_limiter.go`, `internal/server/registry/registry.go`

1. **Inject Config into `NewTunnelProxy` (`ProxyConfig`)**:
   - Stop using package-level global singletons `defaultRateLimiter` & global `semaphores` map! Move them onto a clean `TunnelProxy` struct initialized with `MaxStreams`, `RateLimit`, and `RateBurst`.
   - Store the tunnel's `*StreamSemaphore` directly inside `registry.Tunnel` (or attach an eviction callback `onExpire(subdomain)`!).
     - Why is putting `*StreamSemaphore` inside `registry.Tunnel` cleaner? **Zero extra map lookup on the hot path**, AND when `Registry.StartCleaner` deletes an expired tunnel, Go's GC reclaims its semaphore automatically — **zero memory leak!**
2. **Add `EvictKey(key string)` to `RateLimiter`**:
   - Periodically prune stale buckets (or hook `onExpire` from `StartCleaner`) so long-running servers don't accumulate millions of dead IP/subdomain buckets in RAM.
3. **Yamux Server & Client Pool Config Tuning**:
   - Check Yamux `MaxStreamWindowSize` (default 256 KB) and `AcceptBacklog` (default 256!) in `internal/server/session.go` and `internal/client/session.go`!
   - **HUGE DISCOVERY**: Yamux's default `AcceptBacklog` is `256`. Under a sudden spike of 1,000 simultaneous streams, streams beyond 256 can backpressure/timeout unless `cfg.AcceptBacklog` is tuned (e.g. `1024`)! Test and tune that deliberately!

---

## ⚪ Step 6: The 1,000+ Concurrent Streams Benchmark, `-race` & `pprof` Audit (Both — 60 min)

### 6A. Write High-Concurrency Stress Test (`internal/server/proxy/load_test.go`)
**What the test MUST simulate in-process:**
1. Boot a fast local HTTP test server (mocking `localhost:3000`).
2. Start full Tunnel Server (`listener` + `proxy` with `MaxStreams: 1200`, `RateBurst: 2000`) & Client (`Yamux` + `ListenForServerStreams` + `ForwardToLocal`) over real loopback TCP sockets!
3. Capture baseline `runtime.NumGoroutine()`.
4. Launch **1,000 concurrent goroutines** using a `sync.WaitGroup` barrier, all hitting `http://stress.tunnel.dev` simultaneously through **ONE single Yamux TCP connection**!
5. Assert:
   - **All 1,000 requests** return `200 OK` with intact bodies!
   - Measure total elapsed time, throughput (req/sec), and p95 latency.
   - Wait 200ms after completion (and close tunnel) $\rightarrow$ assert `runtime.NumGoroutine()` returns cleanly near baseline (no leaked `io.Copy` or cancel watcher goroutines!).

### 6B. Race Detector Verification (`go test -race`)
Remember earlier on Windows, MinGW `gcc` gave `sorry, unimplemented: 64-bit mode not compiled in` when compiling with `-race` (`CGO_ENABLED=1`).
- Document & verify running `go test -race -count=1 ./...` cleanly inside Linux/Docker (`golang:1.26` container) or WSL2 — **must pass with ZERO data races!**

### 6C. Live `pprof` Profiling Audit
1. While running a sustained 1,000-stream load test against `cmd/server`:
   ```bash
   go tool pprof -http=:6060 "http://localhost:9090/debug/pprof/goroutine?..."
   go tool pprof -http=:6061 "http://localhost:9090/debug/pprof/heap?..."
   ```
2. Inspect `goroutine` profile before, during, and after load to **prove 0 leaked goroutines** and bounded heap allocation!
