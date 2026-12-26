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
	"github.com/apoorvslst/go-ngrok/internal/server/proxy"
	"github.com/apoorvslst/go-ngrok/internal/server/registry"
	"github.com/apoorvslst/go-ngrok/internal/store"
)

func main() {
	config.SetupLogger(true)

	// 1. Load configuration (CLI Flags > Environment Variables > Defaults) & print masked banner
	cfg := config.LoadServerConfig()
	cfg.PrintBanner()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 2. Initialize Auth & Session Store (PostgreSQL when DSN is set, else seeded MemoryStore)
	var authStore store.Store
	if cfg.PostgresDSN != "" {
		pgStore, err := store.NewPostgresStore(ctx, cfg.PostgresDSN)
		if err != nil {
			slog.Error("failed to connect to postgres", "err", err)
			os.Exit(1)
		}
		defer pgStore.Close()
		authStore = pgStore
		slog.Info("connected to PostgreSQL auth & session store")
	} else {
		mem := store.NewMemoryStore()
		_, _ = mem.SeedStaticToken("dev@local", cfg.StaticToken)
		authStore = mem
		slog.Info("using in-memory auth store (set -dsn or TUNNEL_POSTGRES_DSN for Postgres)")
	}

	// 3. In-Memory Registry + Grace Period Background Cleaner
	reg := registry.NewRegistry()
	go reg.StartCleaner(ctx, 5*time.Second)

	// 4. Start Public HTTP Server (:8080) with configurable rate & stream limits
	proxyCfg := proxy.ProxyConfig{
		MaxStreams:  cfg.MaxStreams,
		RateLimit:   cfg.RateLimit,
		RateBurst:   cfg.RateBurst,
		GracePeriod: cfg.GracePeriod,
	}
	publicSrv := httpserver.NewPublicServerWithConfig(cfg.PublicAddr, reg, cfg.DomainRoot, proxyCfg)
	go func() {
		slog.Info("public HTTP listener starting", "addr", cfg.PublicAddr)
		if err := publicSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("public listener failed", "err", err)
		}
	}()

	// 5. Start Private Admin Server (:9090) for /metrics, /healthz, /readyz, /debug/pprof/, and /api/admin/*
	adminSrv := httpserver.NewAdminServerWithStore(cfg.AdminAddr, reg, authStore, cfg.DomainRoot, cfg.AdminToken)
	go func() {
		slog.Info("admin observability listener starting", "addr", cfg.AdminAddr)
		if err := adminSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("admin listener failed", "err", err)
		}
	}()

	// 6. Start Control Listener (:9000) for developer laptop connections
	go func() {
		slog.Info("starting control server", "addr", cfg.ControlAddr)
		if err := server.StartListenerWithGrace(ctx, cfg.ControlAddr, authStore, cfg.DomainRoot, reg, cfg.TLSCert, cfg.TLSKey, cfg.GracePeriod); err != nil {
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
