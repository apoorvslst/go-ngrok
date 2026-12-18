package main

import (
	"context"  // Coordinates clean shutdown signals across background goroutines
	"errors"   // Checks for expected http.ErrServerClosed during graceful shutdown
	"log/slog" // Structured logger
	"net/http" // Standard HTTP server errors
	"os"
	"time" // Shutdown drain timeouts and cleaner ticker interval

	"github.com/apoorvslst/go-ngrok/internal/config"
	"github.com/apoorvslst/go-ngrok/internal/server"
	"github.com/apoorvslst/go-ngrok/internal/server/httpserver"
	"github.com/apoorvslst/go-ngrok/internal/server/lifecycle"
	"github.com/apoorvslst/go-ngrok/internal/server/registry"
	"github.com/apoorvslst/go-ngrok/internal/store"
)

const (
	AuthToken   = "dev-secret-token"
	AdminToken  = "dev-admin-token"
	DomainRoot  = "tunnel.dev"
	ControlAddr = ":9000"
	PublicAddr  = ":8080"
	AdminAddr   = ":9090"
)

func main() {
	config.SetupLogger(true)

	// Root context used to notify background workers (Control Listener & Cleaner) to stop.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Initialize Auth & Session Store:
	//    If TUNNEL_POSTGRES_DSN is set, connect to PostgreSQL; otherwise use MemoryStore
	//    seeded with the default local dev token so local runs work with zero setup.
	var authStore store.Store
	if dsn := os.Getenv("TUNNEL_POSTGRES_DSN"); dsn != "" {
		pgStore, err := store.NewPostgresStore(ctx, dsn)
		if err != nil {
			slog.Error("failed to connect to postgres", "err", err)
			os.Exit(1)
		}
		defer pgStore.Close()
		authStore = pgStore
		slog.Info("connected to PostgreSQL auth & session store")
	} else {
		mem := store.NewMemoryStore()
		_, _ = mem.SeedStaticToken("dev@local", AuthToken)
		authStore = mem
		slog.Info("using in-memory auth store (set TUNNEL_POSTGRES_DSN for Postgres)")
	}

	// 2. In-Memory Registry (shared between Control :9000, Public :8080, and Admin :9090)
	reg := registry.NewRegistry()

	// 3. Start Grace Period Background Cleaner (runs every 5s to release expired subdomains)
	go reg.StartCleaner(ctx, 5*time.Second)

	// 4. Start Public HTTP Server (:8080) in a background goroutine
	publicSrv := httpserver.NewPublicServer(PublicAddr, reg, DomainRoot)
	go func() {
		slog.Info("public HTTP listener starting", "addr", PublicAddr)
		if err := publicSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("public listener failed", "err", err)
		}
	}()

	// 5. Start Private Admin Server (:9090) for /metrics, /healthz, /readyz, /debug/pprof/
	adminSrv := httpserver.NewAdminServer(AdminAddr, reg, AdminToken)
	go func() {
		slog.Info("admin observability listener starting", "addr", AdminAddr)
		if err := adminSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("admin listener failed", "err", err)
		}
	}()

	// 6. Start Control Listener (:9000) for developer laptop connections in a background goroutine
	go func() {
		slog.Info("starting control server", "addr", ControlAddr)
		if err := server.StartListener(ctx, ControlAddr, authStore, DomainRoot, reg); err != nil {
			slog.Error("control server stopped with error", "err", err)
		}
	}()

	// 7. Pause here until Ctrl+C (SIGINT) or Docker stop (SIGTERM) arrives.
	lifecycle.WaitForSignal()

	// 8. Graceful Teardown: stop control listener & drain active HTTP requests cleanly.
	cancel()
	_ = lifecycle.ShutdownHTTP(publicSrv, 5*time.Second)
	_ = lifecycle.ShutdownHTTP(adminSrv, 2*time.Second)

	slog.Info("tunnel server exited cleanly")
}
