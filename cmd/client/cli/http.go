package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/client"
	"github.com/apoorvslst/go-ngrok/internal/client/forwarder"
	"github.com/apoorvslst/go-ngrok/internal/client/telemetry"
	"github.com/apoorvslst/go-ngrok/internal/config"
	"github.com/apoorvslst/go-ngrok/internal/inspector"
	"github.com/spf13/cobra"
)

var httpCmd = &cobra.Command{
	Use:   "http [port]",
	Short: "Start an HTTP tunnel to a local web server (e.g. tunnel http 3000)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		portStr := args[0]
		port, err := strconv.Atoi(portStr)
		if err != nil || port <= 0 || port > 65535 {
			return fmt.Errorf("invalid port '%s': port must be between 1 and 65535", portStr)
		}

		localTarget := fmt.Sprintf("localhost:%d", port)
		inspectorAddr := fmt.Sprintf(":%d", inspectorPort)
		cfg := config.LoadClientConfig(serverAddr, token, port, subdomain, hostHeader, basicAuth, inspectorAddr)
		if cfg.BasicAuth != "" && !strings.Contains(cfg.BasicAuth, ":") {
			return fmt.Errorf("invalid --basic-auth value: expected format username:password")
		}

		config.SetupLogger(true)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		// 1. Initialize Inspector Engine (100 requests fixed ring buffer)
		inspectorStorage := inspector.NewRingBuffer(100)
		forwarder.SetInspectorStorage(inspectorStorage)

		inspectorServer := inspector.NewServer(cfg.Inspector, inspectorStorage, localTarget)
		go func() {
			if err := inspectorServer.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("inspector web server stopped with error", "err", err)
			}
		}()
		defer inspectorServer.Close()

		// 2. Exponential Backoff Config for reconnection
		bCfg := client.BackoffConfig{
			BaseDelay:  1 * time.Second,
			MaxDelay:   15 * time.Second,
			MaxRetries: 0, // 0 = retry forever until user presses Ctrl+C
		}

		slog.Info("GoNgrok Client starting with Cobra CLI...",
			"subdomain", cfg.Subdomain,
			"target", localTarget,
			"server", cfg.ServerAddr,
			"tls", useTLS,
		)

		// 3. Auto-Reconnect Engine
		err = client.RetryWithBackoff(ctx, bCfg, "tunnel-client", func() error {
			conn, err := client.ConnectWithOptions(cfg.ServerAddr, useTLS, tlsInsecure)
			if err != nil {
				return fmt.Errorf("connection error: %w", err)
			}
			defer conn.Close()

			authResp, err := client.PerformClientHandshakeWithAuth(conn, cfg.Token, cfg.Subdomain, cfg.BasicAuth)
			if err != nil {
				return fmt.Errorf("handshake failed: %w", err)
			}

			activeSubdomain := cfg.Subdomain
			if authResp.AssignedSubdomain != "" {
				activeSubdomain = authResp.AssignedSubdomain
			}

			dashboard := telemetry.NewTerminalDashboard(activeSubdomain, "http://"+localTarget, authResp.AssignedURL)
			dashboard.RenderBanner()
			fmt.Println("Press Ctrl+C to quit.")

			dashCtx, dashCancel := context.WithCancel(ctx)
			defer dashCancel()
			go dashboard.StartLiveLoop(dashCtx, 2*time.Second)

			session, err := client.NewYamuxClientSession(conn)
			if err != nil {
				return fmt.Errorf("yamux client session failed: %w", err)
			}
			defer session.Close()

			// Close the Yamux session and TCP socket as soon as Ctrl+C cancels ctx,
			// otherwise AcceptStream() blocks forever and the client never exits.
			sessionCtx, sessionCancel := context.WithCancel(ctx)
			defer sessionCancel()
			go func() {
				<-sessionCtx.Done()
				_ = session.Close()
				_ = conn.Close()
			}()

			slog.Info("Yamux client session ready. Forwarding traffic to local app...")
			client.ListenForServerStreamsWithHost(session, localTarget, cfg.HostHeader)

			return fmt.Errorf("connection lost, initiating reconnect...")
		})

		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("client terminated with error", "err", err)
			if errors.Is(err, client.ErrPermanent) {
				return err
			}
		} else {
			slog.Info("client gracefully stopped.")
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(httpCmd)
}

