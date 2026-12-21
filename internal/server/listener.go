package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/metrics"
	"github.com/apoorvslst/go-ngrok/internal/server/registry"
	"github.com/apoorvslst/go-ngrok/internal/store"
)

// StartListener starts the control server using a backing Store for SHA-256 token
// auth, subdomain ownership, and session logging, blocking until ctx is cancelled.
func StartListener(ctx context.Context, addr string, st store.Store, domainRoot string, reg *registry.Registry) error {
	lc := net.ListenConfig{}
	listener, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to bind control listener on %s: %w", addr, err)
	}
	defer listener.Close()

	slog.Info("control server listening", "addr", addr)

	var wg sync.WaitGroup

	// Clear the connection listener when ctx cancels so listener.Accept() unblocks
	// immediately instead of hanging until one more laptop connects.
	go func() {
		<-ctx.Done()
		slog.Info("shutting down control listener...")
		listener.Close()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				wg.Wait()
				return nil
			default:
				slog.Error("error accepting control connection", "err", err)
				continue
			}
		}

		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			handleConnection(ctx, c, st, domainRoot, reg)
		}(conn)
	}
}

// handleConnection performs handshake, elevates to Yamux, records session lifecycle,
// and manages grace period on disconnect.
func handleConnection(ctx context.Context, conn net.Conn, st store.Store, domainRoot string, reg *registry.Registry) {
	defer conn.Close()

	remoteAddr := conn.RemoteAddr().String()

	// 1. Perform authentication + ownership handshake (raw token is never logged)
	hello, principal, err := PerformHandshakeWithStore(ctx, conn, st, domainRoot)
	if err != nil {
		slog.Warn("handshake failed", "remote_addr", remoteAddr, "err", err)
		return
	}

	// 2. Elevate the TCP connection to a Yamux multiplexed session
	session, err := NewYamuxServerSession(conn)
	if err != nil {
		slog.Error("failed to create yamux server session", "remote_addr", remoteAddr, "err", err)
		return
	}
	defer session.Close()

	// Try Reattach first so a laptop that blinked off Wi-Fi within the 45s grace
	// window seamlessly picks up its held subdomain instead of getting rejected as
	// "already registered".
	err = reg.Reattach(hello.DesiredSubdomain, hello.Token, session, remoteAddr)
	if err != nil {
		if regErr := reg.Register(hello.DesiredSubdomain, session, remoteAddr, hello.Token); regErr != nil {
			slog.Error("failed to register tunnel in registry", "subdomain", hello.DesiredSubdomain, "err", regErr)
			return
		}
	}

	// Store optional visitor Basic Auth credentials ("user:pass") from client handshake.
	reg.SetBasicAuth(hello.DesiredSubdomain, hello.BasicAuth)

	// Record session lifecycle in Postgres/Memory using background context on close,
	// because ctx may already be cancelled when the server itself is shutting down.
	dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
	sessionID, sessErr := st.StartSession(dbCtx, principal.TokenID, hello.DesiredSubdomain)
	dbCancel()
	if sessErr != nil {
		slog.Warn("failed to record tunnel session start", "subdomain", hello.DesiredSubdomain, "err", sessErr)
	} else {
		defer func() {
			endCtx, endCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer endCancel()
			_ = st.EndSession(endCtx, sessionID, 0, 0)
		}()
	}

	// On disconnect: hold the reservation in grace period for 45s so the client can auto-reconnect
	defer reg.MarkGracePeriod(hello.DesiredSubdomain, 45*time.Second)

	// Gauge metric: +1 when a client laptop connects, and defer -1 when it disconnects.
	metrics.ActiveTunnels.Inc()
	defer metrics.ActiveTunnels.Dec()

	slog.Info("client authenticated & tunnel active!",
		"remote_addr", remoteAddr,
		"user_id", principal.UserID,
		"subdomain", hello.DesiredSubdomain,
		"os", hello.OSPlatform,
	)

	// Keep alive until client disconnects or connection drops
	<-session.CloseChan()
	slog.Info("client disconnected, entering grace period",
		"remote_addr", remoteAddr,
		"subdomain", hello.DesiredSubdomain,
	)
}

/*
Real-world picture (the laptop check-in door on :9000):

Visitors use :8080; developer laptops connect outbound to :9000 so home Wi-Fi
routers and 4G/5G firewalls don't block them. For each laptop connection:
  1. Run the auth and subdomain-ownership handshake.
  2. Upgrade the single TCP socket into a Yamux session so hundreds of requests
     can share that one pipe side by side.
  3. Reattach to an existing grace-period slot (if the laptop just recovered from
     a brief network drop) or register a fresh tunnel entry.
  4. Record the session start in the store, wait until the laptop disconnects,
     then mark the session ended and hold the subdomain for 45 seconds.
*/
