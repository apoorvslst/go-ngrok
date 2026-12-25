package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"
	"github.com/apoorvslst/go-ngrok/internal/config"
	"github.com/apoorvslst/go-ngrok/internal/server"
	"github.com/apoorvslst/go-ngrok/internal/server/httpserver"
	"github.com/apoorvslst/go-ngrok/internal/server/registry"
)

//Server ke main.go mein CLI flags ke through token, domain root aur ports configure hote hain
func main() {
	controlAddr := flag.String("control", ":9000", "Control plane address (clients connect here)")
	publicAddr := flag.String("public", ":8080", "Public HTTP address (visitors arrive here)")
	domainRoot := flag.String("domain", "tunnel.dev", "Root domain, e.g. 20.1.2.3.sslip.io")
	authToken := flag.String("token", "dev-secret-token", "Shared auth token for clients")
	flag.Parse()

	config.SetupLogger(true)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// 1. In-Memory Registry (shared between both listeners)
	reg := registry.NewRegistry()
	go reg.StartCleaner(ctx, 5*time.Second)

	// 2. Start Public HTTP Listener in background goroutine
	go func() {
		if err := httpserver.StartPublicListener(*publicAddr, reg, *domainRoot); err != nil && err != http.ErrServerClosed {
			slog.Error("public listener failed", "err", err)
		}
	}()

	// 3. Start Control Listener for client connections
	slog.Info("starting control server", "control_addr", *controlAddr, "public_addr", *publicAddr, "domain", *domainRoot)
	err := server.StartListener(ctx, *controlAddr, *authToken, *domainRoot, reg)
	if err != nil {
		slog.Error("error starting control server", "err", err)
	}
}

/*
 💡 Real-World Flow Example: Two-Listener Server Architecture

 1. main() creates a single shared Registry:
    - Thread-safe mapping of subdomain -> live Yamux session.

 2. Goroutine 1: Public HTTP Listener (:8080)
    - Internet visitors, web browsers, and webhooks arrive here.
    - Extracts subdomain from Host header and looks up active tunnel in Registry.

 3. Goroutine 2: Control Listener (:9000)
    - Developer laptops (CLI clients) connect here.
    - Authenticates handshake, wraps connection in Yamux, and registers the subdomain.
    - When client disconnects, unregisters the subdomain automatically.
*/
