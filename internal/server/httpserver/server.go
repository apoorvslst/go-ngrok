package httpserver

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/server/middleware"
	"github.com/apoorvslst/go-ngrok/internal/server/proxy"
	"github.com/apoorvslst/go-ngrok/internal/server/registry"
)

// NewPublicServerWithConfig builds the hardened public *http.Server using explicit
// ProxyConfig limits and hooks tunnel expiration into cache eviction so stale
// rate-limiter buckets and semaphores never leak RAM.
func NewPublicServerWithConfig(addr string, reg *registry.Registry, rootDomain string, cfg proxy.ProxyConfig) *http.Server {
	tp := proxy.NewTunnelProxyWithConfig(reg, rootDomain, cfg)
	if reg != nil {
		reg.SetOnExpire(tp.EvictTunnel)
	}

	protectedHandler := middleware.Recoverer(middleware.RequestID(tp))

	return &http.Server{
		Addr:              addr,
		Handler:           protectedHandler,
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    1 << 20,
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
