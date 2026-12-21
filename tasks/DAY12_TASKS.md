# 📅 Day 12 — Protocol Upgrades: WebSockets (`http.Hijacker`), Host Header Rewriting, Proxy Headers & Visitor Basic Auth (Odin Project Style)

> **Rule**: Hum code direct inject nahi karenge. Hum batayenge KYA likhna hai, KIS file mein, KAUNSA function, KAUNSA concept pehle samjho. Har ek function tum khud likhoge.
>
> **Apoorv (Server)** = 🔵 | **Gaurav (Client)** = 🟢 | **Both** = ⚪

---

## 🗺️ Day 12 Overview: Making Every Modern Web App Work

Now that our Day 1–10 engine is wired seamlessly, let's test it mentally against real-world apps:
1. **Vite / Next.js / React Hot Reload (HMR) & Chat Apps:**
   They send `Upgrade: websocket` expecting `101 Switching Protocols` and a long-lived two-way socket. Right now, `httputil.ReverseProxy` fails on WebSockets over our custom `Yamux` dialer setup unless connection hijacking + upstream flushing are handled cleanly.
2. **The Vite "Invalid Host Header" Block (`403 Forbidden`):**
   Vite/Webpack on `localhost:5173` inspects `Host: rahul.tunnel.dev:8080`, assumes DNS rebinding attack, and slams the door with `403 Forbidden`!
3. **Real Visitor IP Blindness (`X-Forwarded-For` / `X-Forwarded-Proto`) & Upstream Stalls:**
   Without explicit proxy headers, `localhost:3000` thinks every visitor's IP is the tunnel server! And without transport timeouts (`ResponseHeaderTimeout`, `IdleConnTimeout`), a hung local backend stalls server goroutines forever.
4. **Private Client Demos (Visitor Basic Auth):**
   Anyone guessing `http://rahul.tunnel.dev:8080` can browse private work unless the developer protects the tunnel with credentials.

```text
Visitor Browser / Vite HMR / Socket.io
                  │
                  ▼
     [ Public Port :8080 — Apoorv 🔵 ]
       ├── 1. Middleware: Recoverer -> RequestID -> Metrics
       ├── 2. Basic Auth Check (subtle.ConstantTimeCompare -> 401 if wrong)
       ├── 3. Rate Limiter + Stream Semaphore (MUST run before hijack!)
       └── 4. Branch by Protocol:
              ├── WebSocket (`Upgrade: websocket`) -> http.Hijacker -> Yamux Stream
              └── Standard HTTP / SSE -> ReverseProxy + Transport Timeouts + X-Forwarded-*
                  │
                  ▼ Yamux Virtual Stream (:9000)
     [ Client Forwarder — Gaurav 🟢 ]
       ├── Detects `Upgrade: websocket` -> Raw Bidirectional Pipe (Never block WS!)
       └── Regular HTTP -> Host Header Rewrite (if enabled) + TeeReader Inspector + Telemetry
                  │
                  ▼
     [ Rahul's Local App (Vite :5173 / Next :3000 / Express) ]
```

---

## 🔵 Step 1: Concept — HTTP `101 Switching Protocols` & `http.Hijacker` (Apoorv — 20 min)

### 🧠 The Mental Model:
In normal HTTP, Go's `http.Server` owns the underlying TCP connection. When `ServeHTTP(w, r)` returns, Go decides whether to close or keep-alive the socket for the *next* HTTP request.

WebSockets break that contract:
```http
GET /ws HTTP/1.1
Host: rahul.tunnel.dev:8080
Upgrade: websocket
Connection: Upgrade
Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==
Sec-WebSocket-Version: 13
```
If the local backend accepts, it replies `HTTP/1.1 101 Switching Protocols` and from that moment on, the wire carries binary WebSocket frames forever until closed.

### 🛠️ How `http.Hijacker` Solves It:
```go
hijacker, ok := w.(http.Hijacker)
clientConn, brw, err := hijacker.Hijack()
```
Calling `Hijack()` forces Go's `net/http` server to hand over raw custody of `clientConn` (`net.Conn`) and any already-buffered bytes (`brw.Reader`). From there, `io.Copy` links `clientConn` directly to `yamux.Stream`!

### ⚠️ Critical Concurrency Pitfall:
- Do NOT hijack *before* checking **RateLimiter**, **BasicAuth**, and **StreamSemaphore.TryAcquire()**!
- Hold the semaphore token (`sem.Release()`) for the **entire lifetime of the hijacked WebSocket connection**, releasing it inside the hijack goroutine's `defer` so 5,000 idle WebSocket tabs can't bypass the stream cap!
- Also remember: `ResponseWriterWrapper` (from Day 9 Metrics) **must implement `Hijack() (net.Conn, *bufio.ReadWriter, error)`** by delegating to the underlying `ResponseWriter`—otherwise `w.(http.Hijacker)` will return `ok == false` after wrapping! (Huge real-world Go gotcha!)

---

## 🔵 Step 2: Server WebSocket Hijacker & `Hijacker` Wrapper Fix (Apoorv — 55 min)

### Files: `internal/metrics/metrics.go` & `internal/server/proxy/websocket.go`

1. **Fix `ResponseWriterWrapper` in `internal/metrics/metrics.go`:**
   - Implement `Hijack() (net.Conn, *bufio.ReadWriter, error)` by checking `h, ok := rw.ResponseWriter.(http.Hijacker)` and delegating to `h.Hijack()`.
   - Also implement `Flush()` (`http.Flusher`) so Server-Sent Events (SSE) through the tunnel stream immediately without buffering!
2. **Build `internal/server/proxy/websocket.go`:**
   - `IsWebSocketRequest(r *http.Request) bool`: case-insensitive check on `Upgrade` (`websocket`) and `Connection` (contains `upgrade`).
   - `HandleWebSocketHijack(w, r, session, subdomain, releaseFn func()) error` (or `bool`):
     - Opens Yamux stream (`session.OpenStream()`).
     - Hijacks `w.(http.Hijacker)`. Note: **Hijack returns `net.Conn`; after hijacking, `http.Error` CANNOT be written to `w`!** Write raw error to `clientConn` if needed.
     - Writes initial HTTP upgrade headers via `r.Write(stream)` + flushes `brw.Reader.Buffered()`.
     - Ties `r.Context()` cancellation to closing connections, runs two `io.Copy` goroutines (`errChan := make(chan error, 2)`), waits for completion, closes both sockets cleanly, and calls `defer releaseFn()`.

---

## 🔵 Step 3: Explicit `X-Forwarded-*` Headers & Upstream Stall Timeouts (Apoorv — 35 min)

### File: `internal/server/proxy/proxy.go`

Look at `PROBLEM_STATEMENT.md §11` ("Upstream stalls -> per-request / response header / idle timeouts") and `§12` ("Explicit `X-Forwarded-For` / `X-Forwarded-Proto` handling"):

1. **Inject Proxy Headers inside `Director`:**
   - Extract visitor IP from `r.RemoteAddr` via `net.SplitHostPort`. Append cleanly to existing `X-Forwarded-For` if Caddy/load balancer already populated it.
   - Set `X-Real-IP` (if absent).
   - Set `X-Forwarded-Proto`: `"https"` if `r.TLS != nil` OR incoming `X-Forwarded-Proto == "https"`, else `"http"`.
   - Set `X-Forwarded-Host` (preserve `r.Host`).
2. **Enforce Transport Timeouts:**
   Configure `http.Transport` explicitly (don't leave defaults infinite!):
   - `DialContext`: bound with timeout (`ctx`) + Yamux stream cancel hook.
   - `ResponseHeaderTimeout`: e.g. `30 * time.Second` (if local app hangs without even returning headers, fail cleanly with `504/502` instead of leaking a goroutine forever!).
   - `IdleConnTimeout`: `90 * time.Second` (note: we open one Yamux stream per request or pool cleanly—test `DisableKeepAlives: true` vs pooled transport carefully so closed Yamux streams aren't reused stale!).
   - **`FlushInterval: -1`** on `httputil.ReverseProxy` so SSE / AI streaming / chunked responses flush instantaneously!

---

## 🔵 Step 4: Visitor Basic Auth Middleware & Protocol Extension (Apoorv — 45 min)

### Files: `internal/protocol/messages.go`, `internal/server/registry/registry.go`, `internal/server/handshake.go`, `internal/server/middleware/basicauth.go`

1. **Extend `HelloMessage`** (`internal/protocol/messages.go`):
   - Add `BasicAuth string \`json:"basic_auth,omitempty"\`` (format `"user:pass"` or empty). `omitempty` keeps all Day 2 codec tests passing!
2. **Store `BasicAuth` in `registry.Tunnel`** (`registry.go`):
   - Pass it during `Register()` / `Reattach()` from `listener.go`.
3. **Implement `BasicAuthMiddleware`** (`internal/server/middleware/basicauth.go`):
   - If `expectedCreds == ""`, pass through immediately.
   - Extract `user, pass, ok := r.BasicAuth()`.
   - Compare using **`crypto/subtle.ConstantTimeCompare`** (prevents timing side-channel attacks!).
   - On failure: set `w.Header().Set("WWW-Authenticate", \`Basic realm="Tunnel Access"\`)` and return `401 Unauthorized`.
   - Run this check **before** `WebSocket` hijack, `RateLimiter`, or `StreamSemaphore` so unauthenticated attackers cannot burn your WebSocket slots or stream concurrency!
   - Write unit tests (`basicauth_test.go`): valid creds $\rightarrow$ 200, wrong password $\rightarrow$ 401 with header, missing auth $\rightarrow$ 401, empty config $\rightarrow$ bypasses cleanly.

---

## 🟢 Step 5: Concept — The Host Header Trap & WebSocket Stream Pass-Through (Gaurav — 15 min)

### 🧠 Why Vite / Webpack Returns `403 Invalid Host Header`:
Visitor sends `Host: rahul.tunnel.dev:8080`. Vite only trusts `localhost:5173`.
Meanwhile, if `forwarder.go` blindly calls `http.ReadRequest` on a WebSocket stream:
- Even after `HTTP/1.1 101 Switching Protocols`, WebSocket frames aren't HTTP anymore! Calling `http.ReadResponse` or closing after a single exchange kills live WebSockets!

**Gaurav's rule for `forwarder.go`:**
1. Peek/read the first HTTP request cleanly.
2. Check if it has `Upgrade: websocket` (case-insensitive!).
   - **If WebSocket**: Rewrite `Host` header (if `--host-header` is set), send `req.Write(localConn)`, record the upgrade event in Inspector/Telemetry, and **immediately switch to full-duplex `rawBidirectionalCopy(stream, localConn)`** (until either closes)!
   - **If Normal HTTP**: Rewrite `Host` (if set), capture request + response via `inspector.CaptureRequest` & `CaptureResponse`, pipe response back, and update Telemetry + SSE Broadcaster!

---

## 🟢 Step 6: Client Host Header Rewriter & WS-Aware Forwarder (Gaurav — 60 min)

### Files: `internal/client/forwarder/rewrite.go`, `internal/client/forwarder/forwarder.go`, `internal/client/stream_worker.go`

1. **Create `ForwardConfig` / Host Rewriter helper (`rewrite.go`)**:
   ```go
   type ForwardOptions struct {
       LocalAddr  string
       HostHeader string // e.g. "localhost:5173" (empty = preserve visitor Host)
       Dashboard  *telemetry.TerminalDashboard
       Broadcaster *inspector.Broadcaster
   }
   ```
   - Implement `ApplyHostRewrite(req *http.Request, hostOverride string)`:
     - Saves `original := req.Host` into `X-Forwarded-Host` (if not already set).
     - Sets `req.Host = hostOverride` and `req.Header.Set("Host", hostOverride)`.
2. **Make `forwarder.go` WebSocket-Safe**:
   - After `http.ReadRequest(bufReader)`:
     - Apply host rewrite if configured.
     - Check `IsWebSocketUpgrade(req)`. If true: write upgrade request to `localConn`, record `"101 WS"` entry in Inspector, and enter persistent `rawBidirectionalCopy` (Wait on **both** goroutines or wait cleanly with half-close so neither direction truncates frames!).
     - If normal HTTP: capture body, forward to `localConn`, read response (also beware streaming SSE responses where `http.ReadResponse` works, and stream `resp.Write(stream)` with `Flush` or raw copy for `text/event-stream`!).
   - Keep zero-overhead raw fallback (`rawBidirectionalCopy`) if `http.ReadRequest` sees non-HTTP traffic.
3. **Add unit tests (`internal/client/forwarder/forwarder_test.go`)**:
   - Verify `Host` rewritten to `localhost:5173` while preserving `X-Forwarded-Host`.
   - Verify full bidirectional echo over an actual WebSocket upgrade handshake (`101 Switching Protocols` -> client writes `"ping"` -> local app echoes `"pong"`).

---

## ⚪ Step 7: Live Integration Test — Vite HMR + Basic Auth + Proxy Headers (Both)

1. Run local Vite or Node/Go app (supporting both `/headers` and `/ws` WebSocket echo on `localhost:5173`).
2. Start server (`:9000` / `:8080` / `:9090`).
3. Start client configured with `HostHeader: "localhost:5173"` and `BasicAuth: "demo:secret"`.
4. **Verify all 4 behaviors:**
   - Opening URL without password returns `401 Unauthorized` + browser login dialog.
   - Entering `demo:secret` loads app (`200 OK`) — no `403 Invalid Host Header`!
   - Inspect `/headers` output from local app: `Host == localhost:5173`, `X-Forwarded-Host == apoorv.tunnel.dev:8080`, `X-Forwarded-For` has visitor IP, `X-Request-Id` matches logs!
   - Connect a WebSocket client (`wscat` or browser JS `new WebSocket(...)`) $\rightarrow$ messages flow smoothly in both directions and stay connected!
