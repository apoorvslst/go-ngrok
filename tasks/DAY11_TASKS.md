# 📅 Day 11 — Foundation Wiring, Middleware Stack, Live SSE Inspector & Request Tracing (Odin Project Style)

> **Rule**: Hum code direct inject nahi karenge. Hum batayenge KYA likhna hai, KIS file mein, KAUNSA function, KAUNSA concept pehle samjho. Har ek function tum khud likhoge.
>
> **Apoorv (Server)** = 🔵 | **Gaurav (Client)** = 🟢 | **Both** = ⚪

---

## 🗺️ Day 11 Overview: Closing the Day 7–10 Integration Gap

Before we add WebSockets, Postgres, Cobra CLI, and Docker HTTPS over the next 4 days, let's do an honest systems audit of where our repo stands at Day 10:

Many production modules already exist (`metrics.go`, `lifecycle/shutdown.go`, `semaphore.go`, `recovery.go`, `inspector/storage.go`, `inspector/replay.go`, plus `origin/pr/7`, `origin/pr/8`, `origin/pr/9`), **but they are currently sitting like disconnected Lego bricks**:
- `cmd/server/main.go` does NOT call `lifecycle.WaitForSignal()`, `ShutdownHTTP()`, or expose `/metrics` and `pprof`.
- `internal/server/httpserver/server.go` and `proxy/proxy.go` do NOT wire `Recoverer`, `RateLimiter`, `StreamSemaphore`, `ResponseWriterWrapper`, or `InstrumentHandler` together.
- `origin/pr/8`'s `proxy.go` mistakenly calls `reg.Delete(subdomain)` instead of `reg.MarkGracePeriod(subdomain, 45*time.Second)` — which would silently break Day 6's grace period!
- `cmd/client/main.go` doesn't wire Day 7's Inspector web UI (`:4040`), Day 9's live telemetry dashboard, or Day 10's clean teardown together.
- Our Inspector UI (`localhost:4040`) refreshes manually instead of pushing **live Server-Sent Events (SSE)** as promised in `PROBLEM_STATEMENT.md`.

### Day 11 ka Mission:
**Fuse ALL Day 1–10 engines into one cohesive, runnable system** + upgrade observability to production standard (`request_id`/`tunnel_id` tracing, protected `pprof`, `/healthz`, and non-blocking live SSE Inspector!).

```text
Visitor HTTP Request
       │
       ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ SERVER PUBLIC PIPELINE (:8080) — Apoorv 🔵                              │
│  1. Recoverer Middleware          (Never let a panic kill server)       │
│  2. RequestID & slog Tracer       (Attach unique request_id)            │
│  3. Metrics Wrapper               (Capture StatusCode, Bytes, Latency)  │
│  4. Token Bucket Rate Limiter     (429 Too Many Requests if spammed)    │
│  5. Stream Semaphore              (503 if > N parallel streams)         │
│  6. ReverseProxy + Grace-Safe Cancel (Context cancel -> stream.Close()) │
└──────────────────────────────────┬──────────────────────────────────────┘
                                   │ Yamux Virtual Stream (:9000)
                                   ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ CLIENT PIPELINE (Developer Laptop) — Gaurav 🟢                          │
│  1. Forwarder + Request/Resp Capture (TeeReader 1MB cap)                │
│  2. SSE Broadcaster (Buffered chan -> drop slow UI tabs, never block!)  │
│  3. Telemetry Dashboard Counters     (sync/atomic updates)              │
│  4. Inspector Web UI (:4040)         (Live stream + 1-click Replay)     │
└─────────────────────────────────────────────────────────────────────────┘

SERVER ADMIN PORT (:9090) — Apoorv 🔵
  ├── GET /metrics       (Prometheus scrape)
  ├── GET /healthz       (Liveness check)
  ├── GET /readyz        (Readiness check)
  └── GET /debug/pprof/  (Token-protected CPU/heap/goroutine profiler)
```

---

## ⚪ Step 0: Safe PR Reconciliation (Both — 25 min)

### ⚠️ Merge Hazard Alert!
Check `origin/pr/7`, `origin/pr/8`, and `origin/pr/9` before merging:
1. Keep **all existing server work** on `apoorv`: `internal/metrics/*`, `internal/server/lifecycle/*`, `internal/inspector/replay.go`, `internal/inspector/storage.go`.
2. Bring in from `pr/7`, `pr/8`, `pr/9`:
   - `internal/inspector/capture.go` and `internal/inspector/server.go` (Day 7)
   - `internal/server/limiter/*` (Day 8)
   - `internal/client/telemetry/*` (Day 9)
3. **DO NOT blindly accept `pr/8`'s `proxy.go` line:**
   ```go
   // ❌ WRONG in pr/8: breaks Day 6 Grace Period!
   if tunnel.Session.IsClosed() { reg.Delete(subdomain) ... }

   // ✅ KEEP Day 6 behavior:
   if tunnel.Session == nil || tunnel.Session.IsClosed() {
       reg.MarkGracePeriod(subdomain, 45*time.Second)
       ...
   }
   ```
4. Verify after merge: `go test ./...` passes **100%**.

---

## 🔵 Step 1: Concept — The Middleware Onion & Why Ordering Matters (Apoorv — 15 min)

### 🧠 The Mental Model:
Middleware works like layers of an onion around your handler:
```text
Request ─► Recoverer ─► RequestID ─► Metrics ─► ProxyHandler
Response ◄─ Recoverer ◄─ RequestID ◄─ Metrics ◄─┘
```
**Why must order be exact?**
1. **`Recoverer` MUST be outermost**: If `Metrics` or `RateLimiter` panics, `Recoverer` still catches it and prevents a server-wide process crash.
2. **`RequestID` right inside `Recoverer`**: Every downstream log (`RateLimiter`, `Semaphore`, `Proxy`, `Metrics`) now automatically gets the same `request_id`!
3. **`Metrics` wraps `ProxyHandler`**: Even when `RateLimiter` returns `429` or `Semaphore` returns `503`, `ResponseWriterWrapper` captures that status code so Grafana tracks error spikes!

---

## 🔵 Step 2: Wire Request Tracing, Metrics & Abuse Controls (Apoorv — 50 min)

### 2A. Create Request ID Middleware — `internal/server/middleware/request_id.go`
**What to build:**
- Generate a short random request ID (6 random bytes hex-encoded, or `crypto/rand`)—or honor an incoming `X-Request-Id` header if valid.
- Store it inside `r.Context()` using an unexported typed context key (`type ctxKey struct{}`).
- Set `w.Header().Set("X-Request-Id", reqID)` on the HTTP response AND attach `req.Header.Set("X-Request-Id", reqID)` so the **client forwarder & local app see the exact same ID**!
- Provide a helper `GetRequestID(ctx context.Context) string`.

### 2B. Wire Defense Stack in `internal/server/proxy/proxy.go` & `httpserver/server.go`
In `proxy.go`:
1. Keep Day 6 Grace Period check (`tunnel.State == registry.StateGracePeriod || tunnel.Session == nil || tunnel.Session.IsClosed()` -> `MarkGracePeriod` + `503`).
2. Integrate `limiter.RateLimiter` (`429 Too Many Requests` + `Retry-After: 1`).
3. Integrate `StreamSemaphore` (`TryAcquire()` -> `503 Service Unavailable`, `defer sem.Release()`).
4. Keep Day 8 Context cancellation hook inside `DialContext`:
   ```go
   go func() {
       <-ctx.Done()
       _ = stream.Close()
   }()
   ```
5. Track active streams & metrics (`metrics.ActiveStreams.WithLabelValues(subdomain).Inc()/Dec()`, `ResponseWriterWrapper`, `InstrumentHandler`).
6. Log `request_id` and `subdomain` (`tunnel_id`) via `slog`.

In `internal/server/listener.go`:
- Call `metrics.ActiveTunnels.Inc()` when a tunnel becomes active, and `defer metrics.ActiveTunnels.Dec()` when the session disconnects!

In `internal/server/httpserver/server.go`:
- Instead of bare `http.ListenAndServe(addr, handler)` (which gives you no way to shut down cleanly and leaves slowloris header timeouts open!):
  - Construct and return `*http.Server` (or pass it out) with safe timeouts:
    - `Addr: addr`
    - `Handler: middleware.Recoverer(middleware.RequestID(proxyHandler))`
    - `ReadHeaderTimeout: 10 * time.Second`
    - `MaxHeaderBytes: 1 << 20` (1 MB header cap — `PROBLEM_STATEMENT.md §12`!)

**Acceptance checklist:**
- [ ] Unit test for `RequestID` middleware (`middleware/request_id_test.go`): verifies response header, propagated request header, and `GetRequestID(ctx)`.
- [ ] Simulated panic inside proxy still increments `tunnel_requests_total{status="500"}` cleanly without crashing.

---

## 🔵 Step 3: Wire Graceful Shutdown + Dedicated Admin Server `:9090` (Apoorv — 45 min)

### Files: `internal/server/httpserver/admin.go` & `cmd/server/main.go`

**Why a SEPARATE port (`:9090`) for Admin/Observability?**
You NEVER expose `/metrics` or `/debug/pprof/` on public port `:8080`! Anyone on the internet could dump your Go heap or trigger 30-second CPU profiling (instant DoS).

**What to build in `internal/server/httpserver/admin.go`:**
1. Create an isolated `http.NewServeMux()` (do NOT use `http.DefaultServeMux`, because importing `net/http/pprof` silently registers handlers on `DefaultServeMux`!).
2. Register routes:
   - `GET /metrics` $\rightarrow$ `promhttp.Handler()`
   - `GET /healthz` $\rightarrow$ `200 OK` JSON `{"status":"ok"}`
   - `GET /readyz` $\rightarrow$ `200 OK` when registry & listeners are ready
   - `/debug/pprof/` handlers (`pprof.Index`, `pprof.Cmdline`, `pprof.Profile`, `pprof.Symbol`, `pprof.Trace`) wrapped in a simple **Bearer/Token auth middleware** (`Authorization: Bearer <ADMIN_TOKEN>` using `subtle.ConstantTimeCompare`).
3. Bind in `cmd/server/main.go`:
   - Start Control Listener (`:9000`), Public HTTP Server (`:8080`), Admin Server (`:9090`), and `reg.StartCleaner(ctx, 5*time.Second)`.
   - Replace naive signal wait with Day 10's `lifecycle.WaitForSignal()` + `cancel()` + `lifecycle.ShutdownHTTP(publicSrv, 5*time.Second)` + `lifecycle.ShutdownHTTP(adminSrv, 2*time.Second)`!

---

## 🟢 Step 4: Non-Blocking Live Inspector SSE Broadcaster (Gaurav — 50 min)

### File: `internal/inspector/broadcaster.go`
### Package: `package inspector`

### 🧠 The Architecture Trap (`PROBLEM_STATEMENT.md §9`):
Suppose 5 browser tabs have `http://localhost:4040` open, and 1 browser tab gets paused/frozen in DevTools.
If our proxy forwarder writes directly to browser sockets:
- **Catastrophe**: The frozen browser UI stalls the developer's actual tunnel traffic to `localhost:3000`!

### 🛠️ The Production Solution: Channel Fan-Out with Slow-Client Dropping
Build a non-blocking `Broadcaster`:
```go
type Broadcaster struct {
    mu          sync.RWMutex
    subscribers map[chan *RequestRecord]struct{}
    events      chan *RequestRecord // Buffered (e.g. 256)
}
```
**Key rules to implement:**
1. `Publish(rec *RequestRecord)`: Non-blocking `select { case b.events <- rec: default: }` — **NEVER blocks the forwarder data path**!
2. `Subscribe() chan *RequestRecord` / `Unsubscribe(ch)`: Each open SSE browser tab gets a buffered channel (e.g. size 32).
3. Single background `Run(ctx context.Context)` goroutine loops on `<-b.events` and fans out to every subscriber:
   ```go
   select {
   case subCh <- record:
   default:
       // Slow browser tab — drop event for that tab rather than blocking everyone else!
   }
   ```
4. Expose `GET /api/events` in `internal/inspector/server.go` setting `Content-Type: text/event-stream`, flushing `data: <json>\n\n` via `w.(http.Flusher)`, and automatically updating the embedded HTML UI live when new requests arrive!

---

## 🟢 Step 5: Capture Response Bodies, Wire Telemetry & Clean Client Shutdown (Gaurav — 45 min)

### Files: `internal/inspector/capture.go`, `internal/client/forwarder/forwarder.go`, `cmd/client/main.go`

1. **Response Body Capture (`capture.go`)**:
   - Currently `forwarder.go` only records `StatusCode` and `DurationMs` — `ResponseBody` stays empty!
   - Add `CaptureResponse(resp *http.Response, maxCaptureBytes int64)` using the same `LimitReader` + `TeeReader` + `MultiReader` restoration pattern so Inspector displays **both Request AND Response payloads** safely capped at 1 MB!
2. **Wire Telemetry + Broadcaster (`forwarder.go` & `cmd/client/main.go`)**:
   - After local app responds, publish completed `RequestRecord` (now with `StatusCode`, `DurationMs`, `ResponseBody`) to the SSE `Broadcaster`.
   - Call `dashboard.IncActiveStreams()` / `defer dashboard.DecActiveStreams()` and `dashboard.RecordRequest(durationMs, reqBytes, respBytes)` so Day 9's atomic counters actually move in real time!
   - Propagate `X-Request-Id` into `slog` logs on the client side so `slog` correlates Server log $\leftrightarrow$ Client log!
3. **Graceful Client Teardown (`cmd/client/main.go`)**:
   - Trap both `os.Interrupt` and `syscall.SIGTERM` via `signal.NotifyContext`.
   - When signal triggers while listening for streams, close the Yamux session explicitly (`go func() { <-ctx.Done(); _ = session.Close() }()`) so `AcceptStream()` unblocks immediately and the server cleanly enters Grace Period!

---

## ⚪ Step 6: Day 11 End-to-End Integration Verification (Both)

Run and observe ALL of these passing after integration:
1. **Full Test Suite:** `go test -v ./...` (including new tests for `RequestID`, protected `pprof`, and SSE `Broadcaster` slow-subscriber drop test!).
2. **Live E2E Smoke Run:**
   - Start a test app on `localhost:3000`.
   - Start server (`go run cmd/server/main.go`) & client (`go run cmd/client/main.go`).
   - Open `http://localhost:4040` in browser.
   - Send requests via `curl -H "Host: apoorv.tunnel.dev" http://localhost:8080/hello`:
     - Verify request appears **instantly without refreshing** on `:4040` (SSE working!), including both Request AND Response body!
     - Verify `X-Request-Id` header appears on response and matches server + client `slog` logs.
     - Verify `curl http://localhost:9090/metrics` shows non-zero `tunnel_active_tunnels 1` and `tunnel_requests_total`.
     - Verify `curl http://localhost:9090/debug/pprof/` returns `401` without token and works with admin token.
     - Hit `Ctrl+C` on server while a slow request (`sleep 2s`) is in flight $\rightarrow$ request finishes cleanly with `200 OK` before exit!
