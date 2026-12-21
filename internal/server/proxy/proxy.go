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

// ProxyConfig configures per-tunnel concurrency limits, rate limits, and grace periods.
type ProxyConfig struct {
	MaxStreams  int
	RateLimit   float64
	RateBurst   float64
	GracePeriod time.Duration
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

// TunnelProxy handles visitor HTTP + WebSocket requests, owning its own
// rate limiter and per-tunnel semaphore map so stale keys can be evicted cleanly.
type TunnelProxy struct {
	reg        *registry.Registry
	rootDomain string
	cfg        ProxyConfig
	limiter    *limiter.RateLimiter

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

// injectForwardedHeaders stamps standard proxy headers onto req before forwarding
// down the Yamux stream so the developer's local app knows the real visitor IP,
// original public Host, and whether the visitor arrived over HTTPS.
func injectForwardedHeaders(req *http.Request, incoming *http.Request) {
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

	if incoming.TLS != nil || incoming.Header.Get("X-Forwarded-Proto") == "https" {
		req.Header.Set("X-Forwarded-Proto", "https")
	} else if req.Header.Get("X-Forwarded-Proto") == "" {
		req.Header.Set("X-Forwarded-Proto", "http")
	}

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

	metrics.ActiveStreams.WithLabelValues(subdomain).Inc()
	var releaseOnce sync.Once
	releaseFn := func() {
		releaseOnce.Do(func() {
			sem.Release()
			metrics.ActiveStreams.WithLabelValues(subdomain).Dec()
		})
	}

	// 7. WebSocket Upgrade branch
	injectForwardedHeaders(r, r)
	if HandleWebSocketHijack(rw, r, tunnel.Session, subdomain, reqID, releaseFn) {
		return
	}
	defer releaseFn()

	// 8. ReverseProxy with custom DialContext (Yamux stream) + explicit stall timeouts
	reqDone := make(chan struct{})
	defer close(reqDone)

	proxy := &httputil.ReverseProxy{
		FlushInterval: -1,
		Director: func(req *http.Request) {
			req.URL.Scheme = "http"
			req.URL.Host = r.Host
			req.Host = r.Host
			injectForwardedHeaders(req, r)
		},
		Transport: &http.Transport{
			DisableKeepAlives:     true,
			ResponseHeaderTimeout: 30 * time.Second,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				stream, err := tunnel.Session.OpenStream()
				if err != nil {
					slog.Error("failed to open yamux stream", "subdomain", subdomain, "request_id", reqID, "err", err)
					return nil, err
				}

				go func() {
					select {
					case <-ctx.Done():
						_ = stream.Close()
					case <-reqDone:
						// Request finished normally — exit goroutine immediately, zero leak!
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
