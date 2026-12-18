package proxy

import (
	"context"           // Carries cancellation signals (e.g. when a visitor closes their browser tab)
	"log/slog"          // Structured key-value logging
	"net"               // Network connection interface (net.Conn) & SplitHostPort
	"net/http"          // HTTP request/response types
	"net/http/httputil" // Go's built-in ReverseProxy engine
	"sync"              // RWMutex & sync.Once for safe concurrency & cleanup
	"time"              // Durations for latency measurement, timeouts, and grace period

	"github.com/apoorvslst/go-ngrok/internal/metrics"           // Prometheus metrics + ResponseWriterWrapper
	"github.com/apoorvslst/go-ngrok/internal/server/limiter"    // Token Bucket rate limiter (prevents spam floods)
	"github.com/apoorvslst/go-ngrok/internal/server/middleware" // GetRequestID helper for log correlation
	"github.com/apoorvslst/go-ngrok/internal/server/registry"   // Subdomain lookup & grace period state
	"github.com/apoorvslst/go-ngrok/internal/server/router"     // Extracts subdomain from HTTP Host header
)

var (
	// defaultRateLimiter allows bursts up to 100 requests and refills 50 requests/sec per subdomain.
	defaultRateLimiter = limiter.NewRateLimiter(100.0, 50.0)

	// semaphores caches one StreamSemaphore per subdomain, guarded by an RWMutex.
	semaphoresMu sync.RWMutex
	semaphores   = make(map[string]*StreamSemaphore)
)

// GetTunnelSemaphore returns or creates a StreamSemaphore for the given subdomain
// using double-checked locking (fast read lock first, write lock only if missing).
func GetTunnelSemaphore(subdomain string, maxConcurrent int) *StreamSemaphore {
	semaphoresMu.RLock()                        // Fast read lock: check if semaphore already exists
	sem, exists := semaphores[subdomain]
	semaphoresMu.RUnlock()
	if exists {
		return sem
	}

	semaphoresMu.Lock()                         // Exclusive write lock to create it safely
	defer semaphoresMu.Unlock()
	sem, exists = semaphores[subdomain]         // Re-check in case another goroutine created it while we waited
	if !exists {
		sem = NewStreamSemaphore(maxConcurrent) // Create 0-byte chan struct{} semaphore
		semaphores[subdomain] = sem
	}
	return sem
}

// injectForwardedHeaders stamps standard proxy headers onto req before forwarding
// down the Yamux stream so the developer's local app knows the real visitor IP,
// original public Host, and whether the visitor arrived over HTTPS.
func injectForwardedHeaders(req *http.Request, incoming *http.Request) {
	// 1. Extract real visitor IP (strip ":port" from RemoteAddr like "203.0.113.5:54321")
	if clientIP, _, err := net.SplitHostPort(incoming.RemoteAddr); err == nil && clientIP != "" {
		// If Caddy/load balancer already set X-Forwarded-For, append instead of overwriting
		if prior := req.Header.Get("X-Forwarded-For"); prior != "" {
			req.Header.Set("X-Forwarded-For", prior+", "+clientIP)
		} else {
			req.Header.Set("X-Forwarded-For", clientIP)
		}
		if req.Header.Get("X-Real-IP") == "" {
			req.Header.Set("X-Real-IP", clientIP)
		}
	}

	// 2. Preserve HTTPS protocol if visitor hit TLS directly or Caddy set X-Forwarded-Proto
	if incoming.TLS != nil || incoming.Header.Get("X-Forwarded-Proto") == "https" {
		req.Header.Set("X-Forwarded-Proto", "https")
	} else if req.Header.Get("X-Forwarded-Proto") == "" {
		req.Header.Set("X-Forwarded-Proto", "http")
	}

	// 3. Preserve original public Host (e.g. "apoorv.tunnel.dev:8080") even if the
	// client forwarder later rewrites Host to "localhost:5173" for Vite/Webpack.
	if req.Header.Get("X-Forwarded-Host") == "" && incoming.Host != "" {
		req.Header.Set("X-Forwarded-Host", incoming.Host)
	}
}

// NewTunnelProxy creates an HTTP + WebSocket handler that proxies visitor requests
// through Yamux streams with rate limiting, stream concurrency caps, metrics,
// X-Forwarded-* headers, and upstream stall timeouts.
func NewTunnelProxy(reg *registry.Registry, rootDomain string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startTime := time.Now()                       // Start stopwatch to measure request latency
		rw := metrics.NewResponseWriterWrapper(w)     // Wrap w so we capture final HTTP status & bytes written
		reqID := middleware.GetRequestID(r.Context()) // Read trace ID stamped by RequestID middleware

		// 1. Extract subdomain from Host header (e.g. "apoorv.tunnel.dev:8080" -> "apoorv")
		subdomain, err := router.ExtractSubdomain(r.Host, rootDomain)
		if err != nil {
			slog.Warn("invalid host header", "host", r.Host, "request_id", reqID, "err", err)
			http.Error(rw, "Invalid tunnel URL: "+err.Error(), http.StatusBadRequest)
			return
		}

		// Record Prometheus metrics right before returning.
		defer func() {
			metrics.InstrumentHandler(subdomain, r.Method, time.Since(startTime), rw.StatusCode, r.ContentLength, rw.BytesWritten)
		}()

		// 2. Token Bucket Rate Limiter check -> HTTP 429 if visitor spams too fast
		if !defaultRateLimiter.AllowKey(subdomain) {
			slog.Warn("rate limit exceeded", "subdomain", subdomain, "request_id", reqID, "remote", r.RemoteAddr)
			rw.Header().Set("Retry-After", "1")
			http.Error(rw, "429 Too Many Requests: Rate limit exceeded", http.StatusTooManyRequests)
			return
		}

		// 3. Look up the client's tunnel in the in-memory registry
		tunnel, ok := reg.Get(subdomain)
		if !ok {
			slog.Info("tunnel not found in registry", "subdomain", subdomain, "request_id", reqID)
			http.Error(rw, "Tunnel not found or offline", http.StatusNotFound)
			return
		}

		// 4. Visitor Basic Auth Gate: verify credentials BEFORE opening streams or WebSockets
		// so unauthenticated visitors cannot consume StreamSemaphore slots.
		if !middleware.CheckBasicAuth(tunnel.BasicAuth, rw, r) {
			slog.Warn("visitor basic auth rejected", "subdomain", subdomain, "request_id", reqID, "remote", r.RemoteAddr)
			return
		}

		// 4. Grace Period check: if client briefly dropped, hold subdomain for 45s instead of deleting it
		if tunnel.State == registry.StateGracePeriod || tunnel.Session == nil {
			slog.Info("tunnel is in grace period, client reconnecting", "subdomain", subdomain, "request_id", reqID)
			http.Error(rw, "503 Service Unavailable: Tunnel is reconnecting, please retry in a moment", http.StatusServiceUnavailable)
			return
		}
		if tunnel.Session.IsClosed() {
			reg.MarkGracePeriod(subdomain, 45*time.Second)
			slog.Warn("client session is closed, entered grace period", "subdomain", subdomain, "request_id", reqID)
			http.Error(rw, "503 Service Unavailable: Tunnel client disconnected", http.StatusServiceUnavailable)
			return
		}

		// 5. Stream Semaphore: non-blocking check capping parallel streams at 100 per tunnel
		sem := GetTunnelSemaphore(subdomain, 100)
		if !sem.TryAcquire() {
			slog.Warn("tunnel stream limit reached", "subdomain", subdomain, "request_id", reqID, "in_use", sem.InUse())
			http.Error(rw, "503 Service Unavailable: Tunnel stream limit reached", http.StatusServiceUnavailable)
			return
		}

		// Track live in-flight streams in Prometheus; bundle both cleanups into releaseFn
		// guarded by sync.Once so it is guaranteed to execute exactly once.
		metrics.ActiveStreams.WithLabelValues(subdomain).Inc()
		var releaseOnce sync.Once
		releaseFn := func() {
			releaseOnce.Do(func() {
				sem.Release()
				metrics.ActiveStreams.WithLabelValues(subdomain).Dec()
			})
		}

		// 6. WebSocket Upgrade branch: if "Upgrade: websocket", hijack raw socket and hand
		// releaseFn to the background WebSocket goroutine so the slot stays held until WS closes.
		injectForwardedHeaders(r, r) // Stamp X-Forwarded-* headers for WebSocket upgrades too
		if HandleWebSocketHijack(rw, r, tunnel.Session, subdomain, reqID, releaseFn) {
			return // Do NOT defer releaseFn here; HandleWebSocketHijack owns it now!
		}
		defer releaseFn() // Normal HTTP: release semaphore & decrement gauge when ServeHTTP returns

		// 7. Build ReverseProxy with custom DialContext (Yamux stream) + explicit stall timeouts
		proxy := &httputil.ReverseProxy{
			FlushInterval: -1, // Push SSE / streaming response chunks to visitors immediately!
			Director: func(req *http.Request) {
				req.URL.Scheme = "http"
				req.URL.Host = r.Host
				req.Host = r.Host // Preserve Host header (client forwarder rewrites if --host-header is set)
				injectForwardedHeaders(req, r)
			},
			Transport: &http.Transport{
				DisableKeepAlives:     true,             // Open a fresh Yamux stream per request; never reuse stale closed streams
				ResponseHeaderTimeout: 30 * time.Second, // Abort hung local apps that don't send headers within 30s
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					// Open a lightweight virtual stream inside the existing Yamux TCP connection
					stream, err := tunnel.Session.OpenStream()
					if err != nil {
						slog.Error("failed to open yamux stream", "subdomain", subdomain, "request_id", reqID, "err", err)
						return nil, err
					}

					// Context cancellation hook: if visitor closes browser tab, close Yamux stream immediately
					go func() {
						<-ctx.Done()
						_ = stream.Close()
					}()

					slog.Info("yamux stream opened for visitor request",
						"subdomain", subdomain,
						"request_id", reqID,
						"stream_id", stream.StreamID(),
						"method", r.Method,
						"path", r.URL.Path,
					)
					return stream, nil
				},
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				slog.Error("reverse proxy error", "subdomain", subdomain, "request_id", reqID, "err", err)
				http.Error(w, "Bad Gateway: tunnel client failed to respond", http.StatusBadGateway)
			},
		}

		// 8. Execute reverse proxy using rw (the wrapped ResponseWriter) so metrics are captured!
		proxy.ServeHTTP(rw, r)
	})
}
