package httpserver

import (
	"log/slog" // Structured logger (prints key=value pairs instead of messy plain text)
	"net/http" // Go's built-in HTTP server package
	"time"     // Used for request header timeout durations

	"github.com/apoorvslst/go-ngrok/internal/server/middleware" // Recoverer (panic shield) & RequestID (trace ID)
	"github.com/apoorvslst/go-ngrok/internal/server/proxy"      // Yamux reverse proxy handler
	"github.com/apoorvslst/go-ngrok/internal/server/registry"   // In-memory subdomain -> tunnel phonebook
)

/*
================================================================================
 REAL-WORLD EXAMPLE: The Public Front Gate (Hardened HTTP Server)
================================================================================

Think of NewPublicServer like the main entrance of a busy venue:
1. Middleware Onion:
   Every visitor passes through two outer guards BEFORE reaching the proxy:
   - Recoverer: A circus safety net. If any code panics (crashes), it catches it
     and returns 500 to that single visitor without crashing the whole server!
   - RequestID: Stamps a unique wristband (X-Request-Id) on every request so we
     can trace it across server logs, client logs, and the local app.
2. Slowloris & Header Limits:
   - ReadHeaderTimeout (10s): Drops attackers who open a socket and trickle
     headers 1 byte per minute to tie up server connections.
   - MaxHeaderBytes (1MB): Rejects giant malformed headers before they eat RAM.
================================================================================
*/

// NewPublicServer builds and configures the public *http.Server without starting it yet,
// allowing cmd/server/main.go to call lifecycle.ShutdownHTTP() for graceful draining on Ctrl+C.
func NewPublicServer(addr string, reg *registry.Registry, rootDomain string) *http.Server {
	// Innermost handler: extracts subdomain, enforces rate/stream limits, and proxies over Yamux.
	proxyHandler := proxy.NewTunnelProxy(reg, rootDomain)

	// Wrap like an onion: Recoverer (outermost) -> RequestID -> ProxyHandler.
	protectedHandler := middleware.Recoverer(middleware.RequestID(proxyHandler))

	return &http.Server{
		Addr:              addr,             // Port to listen on (e.g. ":8080")
		Handler:           protectedHandler, // Protected middleware + proxy chain
		ReadHeaderTimeout: 10 * time.Second, // Anti-Slowloris: visitor must finish sending HTTP headers within 10s
		MaxHeaderBytes:    1 << 20,          // 1 MB cap (1 << 20 = 1,048,576 bytes) to block oversized header attacks
	}
}

// StartPublicListener starts the HTTP server that proxies visitor traffic through tunnels.
func StartPublicListener(addr string, reg *registry.Registry, rootDomain string) error {
	srv := NewPublicServer(addr, reg, rootDomain) // Build configured *http.Server
	slog.Info("public HTTP listener starting with recovery & tracing", "addr", addr)
	return srv.ListenAndServe() // Listen and serve until error or graceful Shutdown
}
