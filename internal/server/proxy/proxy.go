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

// ProxyConfig controls per-tunnel safety limits.
// In practice, these keep one noisy visitor or slow local server from dragging
// down every other developer sharing the same relay box.
type ProxyConfig struct {
	MaxStreams  int           // Hard cap on concurrent in-flight HTTP/WS streams per subdomain
	RateLimit   float64       // Token bucket refill speed (requests/sec sustained)
	RateBurst   float64       // Short-term spike allowance before returning 429
	GracePeriod time.Duration // How long to hold a subdomain after a sudden laptop disconnect
}

// DefaultProxyConfig returns safe production defaults.
func DefaultProxyConfig() ProxyConfig {
	return ProxyConfig{
		MaxStreams:  100,
		RateLimit:   50.0,
		RateBurst:   100.0,
		GracePeriod: 45 * time.Second,
	}
}

// TunnelProxy routes public visitor HTTP and WebSocket traffic into the right
// developer's Yamux session. Each instance owns its rate limiter and semaphore
// map (instead of globals) so expired tunnels can be evicted cleanly without
// leaking memory over weeks of uptime.
type TunnelProxy struct {
	reg        *registry.Registry
	rootDomain string
	cfg        ProxyConfig
	limiter    *limiter.RateLimiter

	// RWMutex lets thousands of requests read semaphores concurrently; we only
	// take the write lock the first time a subdomain appears or gets evicted.
	semMu      sync.RWMutex
	semaphores map[string]*StreamSemaphore
}

// Shared default proxy instance for backwards-compatible GetTunnelSemaphore() test helper.
var defaultProxyForTests = NewTunnelProxyWithConfig(nil, "", DefaultProxyConfig())

// GetTunnelSemaphore returns or creates a StreamSemaphore on the default proxy instance.
func GetTunnelSemaphore(subdomain string, maxConcurrent int) *StreamSemaphore {
	return defaultProxyForTests.getSemaphore(subdomain, maxConcurrent)
}

// NewTunnelProxyWithConfig constructs a configured TunnelProxy.
func NewTunnelProxyWithConfig(reg *registry.Registry, rootDomain string, cfg ProxyConfig) *TunnelProxy {
	if cfg.MaxStreams <= 0 {
		cfg.MaxStreams = 100
	}
	if cfg.RateBurst <= 0 {
		cfg.RateBurst = 100
	}
	if cfg.RateLimit <= 0 {
		cfg.RateLimit = 50
	}
	if cfg.GracePeriod <= 0 {
		cfg.GracePeriod = 45 * time.Second
	}
	return &TunnelProxy{
		reg:        reg,
		rootDomain: rootDomain,
		cfg:        cfg,
		limiter:    limiter.NewRateLimiter(cfg.RateBurst, cfg.RateLimit),
		semaphores: make(map[string]*StreamSemaphore),
	}
}

// NewTunnelProxy creates an HTTP + WebSocket handler with default ProxyConfig.
func NewTunnelProxy(reg *registry.Registry, rootDomain string) http.Handler {
	tp := NewTunnelProxyWithConfig(reg, rootDomain, DefaultProxyConfig())
	tp.semaphores = defaultProxyForTests.semaphores
	return tp
}

func (tp *TunnelProxy) getSemaphore(subdomain string, maxConcurrent int) *StreamSemaphore {
	tp.semMu.RLock()
	sem, exists := tp.semaphores[subdomain]
	tp.semMu.RUnlock()
	if exists {
		return sem
	}

	tp.semMu.Lock()
	defer tp.semMu.Unlock()
	sem, exists = tp.semaphores[subdomain]
	if !exists {
		sem = NewStreamSemaphore(maxConcurrent)
		tp.semaphores[subdomain] = sem
	}
	return sem
}

// EvictTunnel removes cached rate-limiter buckets and semaphores when a tunnel expires,
// preventing unbounded RAM growth on long-running servers.
func (tp *TunnelProxy) EvictTunnel(subdomain string) {
	tp.limiter.EvictKey(subdomain)
	tp.semMu.Lock()
	delete(tp.semaphores, subdomain)
	tp.semMu.Unlock()
}

// injectForwardedHeaders copies real visitor details onto the proxied request.
// Without these headers, the developer's local app only sees the tunnel pipe
// (127.0.0.1 over plain http), which breaks Secure cookies, IP-based rate
// limits, and webhook audit logs.
func injectForwardedHeaders(req *http.Request, incoming *http.Request) {
	// net.SplitHostPort strips the ephemeral ":port" suffix from RemoteAddr.
	// If Caddy or an upstream load balancer already set X-Forwarded-For, append
	// instead of overwriting so the full proxy chain stays intact.
	if clientIP, _, err := net.SplitHostPort(incoming.RemoteAddr); err == nil && clientIP != "" {
		if prior := req.Header.Get("X-Forwarded-For"); prior != "" {
			req.Header.Set("X-Forwarded-For", prior+", "+clientIP)
		} else {
			req.Header.Set("X-Forwarded-For", clientIP)
		}
		if req.Header.Get("X-Real-IP") == "" {
			req.Header.Set("X-Real-IP", clientIP)
		}
	}

	// Preserve HTTPS status from direct TLS (r.TLS != nil) or from Caddy's header.
	if incoming.TLS != nil || incoming.Header.Get("X-Forwarded-Proto") == "https" {
		req.Header.Set("X-Forwarded-Proto", "https")
	} else if req.Header.Get("X-Forwarded-Proto") == "" {
		req.Header.Set("X-Forwarded-Proto", "http")
	}

	// Save the public hostname before the client forwarder rewrites Host to
	// localhost:<port> (needed so dev servers like Vite accept the request).
	if req.Header.Get("X-Forwarded-Host") == "" && incoming.Host != "" {
		req.Header.Set("X-Forwarded-Host", incoming.Host)
	}
}

// ServeHTTP implements http.Handler for TunnelProxy.
func (tp *TunnelProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	startTime := time.Now()
	rw := metrics.NewResponseWriterWrapper(w)
	reqID := middleware.GetRequestID(r.Context())

	// 1. Extract subdomain from Host header (e.g. "apoorv.tunnel.dev:8080" -> "apoorv")
	subdomain, err := router.ExtractSubdomain(r.Host, tp.rootDomain)
	if err != nil {
		slog.Warn("invalid host header", "host", r.Host, "request_id", reqID, "err", err)
		http.Error(rw, "Invalid tunnel URL: "+err.Error(), http.StatusBadRequest)
		return
	}

	defer func() {
		metrics.InstrumentHandler(subdomain, r.Method, time.Since(startTime), rw.StatusCode, r.ContentLength, rw.BytesWritten)
	}()

	// 2. Token Bucket Rate Limiter check -> HTTP 429 if visitor spams too fast
	if !tp.limiter.AllowKey(subdomain) {
		slog.Warn("rate limit exceeded", "subdomain", subdomain, "request_id", reqID, "remote", r.RemoteAddr)
		rw.Header().Set("Retry-After", "1")
		http.Error(rw, "429 Too Many Requests: Rate limit exceeded", http.StatusTooManyRequests)
		return
	}

	// 3. Look up the client's tunnel in the in-memory registry
	tunnel, ok := tp.reg.Get(subdomain)
	if !ok {
		slog.Info("tunnel not found in registry", "subdomain", subdomain, "request_id", reqID)
		http.Error(rw, "Tunnel not found or offline", http.StatusNotFound)
		return
	}

	// 4. Visitor Basic Auth Gate: verify credentials BEFORE opening streams or WebSockets
	if !middleware.CheckBasicAuth(tunnel.BasicAuth, rw, r) {
		slog.Warn("visitor basic auth rejected", "subdomain", subdomain, "request_id", reqID, "remote", r.RemoteAddr)
		return
	}

	// 5. Grace Period check: if client briefly dropped, hold subdomain instead of deleting it
	if tunnel.State == registry.StateGracePeriod || tunnel.Session == nil {
		slog.Info("tunnel is in grace period, client reconnecting", "subdomain", subdomain, "request_id", reqID)
		http.Error(rw, "503 Service Unavailable: Tunnel is reconnecting, please retry in a moment", http.StatusServiceUnavailable)
		return
	}
	if tunnel.Session.IsClosed() {
		tp.reg.MarkGracePeriod(subdomain, tp.cfg.GracePeriod)
		slog.Warn("client session is closed, entered grace period", "subdomain", subdomain, "request_id", reqID)
		http.Error(rw, "503 Service Unavailable: Tunnel client disconnected", http.StatusServiceUnavailable)
		return
	}

	// 6. Stream Semaphore: non-blocking check capping parallel streams per tunnel
	sem := tp.getSemaphore(subdomain, tp.cfg.MaxStreams)
	if !sem.TryAcquire() {
		slog.Warn("tunnel stream limit reached", "subdomain", subdomain, "request_id", reqID, "in_use", sem.InUse())
		http.Error(rw, "503 Service Unavailable: Tunnel stream limit reached", http.StatusServiceUnavailable)
		return
	}

	// sync.Once ensures the semaphore slot and ActiveStreams gauge are decremented
	// exactly once, even though either the WebSocket goroutine or defer below may
	// run cleanup depending on which branch handles the request.
	metrics.ActiveStreams.WithLabelValues(subdomain).Inc()
	var releaseOnce sync.Once
	releaseFn := func() {
		releaseOnce.Do(func() {
			sem.Release()
			metrics.ActiveStreams.WithLabelValues(subdomain).Dec()
		})
	}

	// WebSockets cannot go through standard ReverseProxy because they switch from
	// HTTP to a raw two-way byte stream after "101 Switching Protocols".
	// Once HandleWebSocketHijack returns true, it owns calling releaseFn().
	injectForwardedHeaders(r, r)
	if HandleWebSocketHijack(rw, r, tunnel.Session, subdomain, reqID, releaseFn) {
		return
	}
	defer releaseFn()

	// reqDone stops the stream-cancel watcher goroutine below as soon as the
	// request returns normally; otherwise slow/cancelled contexts could pile up
	// idle watcher goroutines in memory.
	reqDone := make(chan struct{})
	defer close(reqDone)

	proxy := &httputil.ReverseProxy{
		// FlushInterval -1 calls Flush() after every write so SSE, chunked
		// responses, and AI token streams arrive in real time instead of stalling
		// inside a buffer.
		FlushInterval: -1,
		Director: func(req *http.Request) {
			req.URL.Scheme = "http"
			req.URL.Host = r.Host
			req.Host = r.Host
			injectForwardedHeaders(req, r)
		},
		Transport: &http.Transport{
			// Open a fresh Yamux stream per HTTP request rather than pooling: reusing
			// a half-closed virtual stream causes flaky EOF/502 errors, and opening
			// a Yamux stream is cheap (no TCP handshake).
			DisableKeepAlives: true,
			// If a local app accepts the connection and hangs before sending even
			// status headers, abort after 30s instead of tying up a goroutine forever.
			ResponseHeaderTimeout: 30 * time.Second,
			// Override DialContext so ReverseProxy sends traffic over the client's
			// existing Yamux session instead of trying to net.Dial the laptop directly
			// (which is unreachable behind home Wi-Fi/NAT or 4G CGNAT).
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				stream, err := tunnel.Session.OpenStream()
				if err != nil {
					slog.Error("failed to open yamux stream", "subdomain", subdomain, "request_id", reqID, "err", err)
					return nil, err
				}

				go func() {
					select {
					case <-ctx.Done():
						// Visitor closed their tab/connection early: tear down the stream
						// so the local app stops doing wasted work.
						_ = stream.Close()
					case <-reqDone:
						// Request finished normally — exit goroutine immediately.
					}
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

	proxy.ServeHTTP(rw, r)
}

/*
Real-world flow (visitor opens https://rahul.tunnel.dev/checkout):

Because Rahul's laptop sits behind home Wi-Fi/NAT, our server cannot dial his
laptop directly. Instead, this handler runs every visitor request through six
quick checkpoints before sending it down Rahul's already-open Yamux pipe:

  1. Extract subdomain ("rahul") from the Host header.
  2. Rate limiter: like a bouncer capping how fast a visitor can knock (429 if spammy).
  3. Registry lookup: find Rahul's active tunnel (404 if offline).
  4. Basic Auth: if Rahul locked his URL with a password, ask the browser for it (401).
  5. Grace check: if Rahul's Wi-Fi just blinked, return 503 so callers know to retry
     instead of claiming his subdomain is gone.
  6. Stream semaphore: like a restaurant with N seats; if all seats are full, turn
     extra requests away immediately (503) so Rahul's laptop doesn't freeze.

Then ReverseProxy swaps out normal TCP dialing (DialContext) for
tunnel.Session.OpenStream(), stamps X-Forwarded-* headers so Rahul's app still
knows the visitor's real IP and HTTPS scheme, and flushes every chunk right away
so streaming responses feel instant.
*/
