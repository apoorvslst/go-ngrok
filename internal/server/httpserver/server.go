package httpserver

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/server/middleware"
	"github.com/apoorvslst/go-ngrok/internal/server/proxy"
	"github.com/apoorvslst/go-ngrok/internal/server/registry"
)

// NewPublicServerWithConfig builds the public visitor *http.Server (:8080) with
// explicit limits and wires registry expiry into cache eviction.
// Passing tp.EvictTunnel as a callback keeps the registry package from having to
// import proxy (which would be a circular import in Go).
func NewPublicServerWithConfig(addr string, reg *registry.Registry, rootDomain string, cfg proxy.ProxyConfig) *http.Server {
	tp := proxy.NewTunnelProxyWithConfig(reg, rootDomain, cfg)
	if reg != nil {
		reg.SetOnExpire(tp.EvictTunnel)
	}

	// Recoverer sits on the outside so even a panic inside RequestID or the proxy
	// is caught and turned into a 500 instead of taking down every active tunnel.
	protectedHandler := middleware.Recoverer(middleware.RequestID(tp))

	return &http.Server{
		Addr:    addr,
		Handler: protectedHandler,
		// Bounds how long a client can drip-feed HTTP request headers (Slowloris defense).
		ReadHeaderTimeout: 10 * time.Second,
		// Caps request headers at 1 MiB so oversized headers can't chew through RAM.
		MaxHeaderBytes: 1 << 20,
	}
}

// NewPublicServer builds and configures the public *http.Server with default ProxyConfig limits.
func NewPublicServer(addr string, reg *registry.Registry, rootDomain string) *http.Server {
	return NewPublicServerWithConfig(addr, reg, rootDomain, proxy.DefaultProxyConfig())
}

// StartPublicListener starts the HTTP server that proxies visitor traffic through tunnels.
func StartPublicListener(addr string, reg *registry.Registry, rootDomain string) error {
	srv := NewPublicServer(addr, reg, rootDomain)
	slog.Info("public HTTP listener starting with recovery & tracing", "addr", addr)
	return srv.ListenAndServe()
}

/*
Real-world picture (the public front gate on :8080):

All internet visitors arrive here (usually via Caddy on :443). Before a request
reaches the proxy, two layers wrap it in order:
  - Recoverer (outer): if a weird request triggers a panic, catch it and return
    500 to that one visitor instead of crashing the process for everyone else.
  - RequestID (inner): tags the request with an X-Request-Id header so you can
    trace the exact same call across server logs, client logs, and your local app.

ReadHeaderTimeout and MaxHeaderBytes prevent slow or giant headers from tying up
connections and memory. SetOnExpire wires the registry's cleanup timer to the
proxy's EvictTunnel so expired subdomains don't leave stale buckets in RAM.
*/
