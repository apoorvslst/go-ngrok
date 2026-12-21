package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/protocol"
	"github.com/apoorvslst/go-ngrok/internal/store"
)

// reservedSubdomains blocks system/infrastructure words so users cannot spoof
// admin panels, APIs, or health endpoints.
var reservedSubdomains = map[string]struct{}{
	"admin":     {},
	"api":       {},
	"www":       {},
	"app":       {},
	"metrics":   {},
	"healthz":   {},
	"readyz":    {},
	"status":    {},
	"tunnel":    {},
	"root":      {},
	"localhost": {},
	"debug":     {},
}

// isValidSubdomain enforces:
// - 3 to 30 characters
// - only lowercase letters, digits, and single hyphens (^[a-z0-9-]{3,30}$)
// - cannot start/end with '-' or contain '--'
// - not in the reserved keyword blocklist
func isValidSubdomain(sub string) bool {
	if len(sub) < 3 || len(sub) > 30 {
		return false
	}
	if strings.HasPrefix(sub, "-") || strings.HasSuffix(sub, "-") || strings.Contains(sub, "--") {
		return false
	}
	if _, isReserved := reservedSubdomains[sub]; isReserved {
		return false
	}

	for _, ch := range sub {
		isLower := ch >= 'a' && ch <= 'z'
		isDigit := ch >= '0' && ch <= '9'
		isHyphen := ch == '-'
		if !(isLower || isDigit || isHyphen) {
			return false
		}
	}
	return true
}

// sendAuthErr tells the client why the handshake was rejected.
// fatal=true means retrying won't help (bad token, invalid/taken subdomain), so
// the client aborts immediately instead of hammering the server in a backoff loop.
// fatal=false means a temporary server/DB hiccup where retrying later makes sense.
func sendAuthErr(conn net.Conn, msg string, fatal bool) {
	_ = protocol.WriteMessage(conn, protocol.AuthResponseMessage{
		Type:         protocol.MsgAuthErr,
		Success:      false,
		ErrorMessage: msg,
		Fatal:        fatal,
		ServerTime:   time.Now().Unix(),
	})
}

// PerformHandshake validates a client HELLO against a single static token.
// Kept for backwards compatibility; production listener uses PerformHandshakeWithStore.
func PerformHandshake(conn net.Conn, validToken string, domainRoot string) (*protocol.HelloMessage, error) {
	mem := store.NewMemoryStore()
	_, _ = mem.SeedStaticToken("default@local", validToken)
	hello, _, err := PerformHandshakeWithStore(context.Background(), conn, mem, domainRoot)
	return hello, err
}

// PerformHandshakeWithStore authenticates the client's API token via SHA-256 lookup,
// sanitizes/assigns the subdomain, enforces ownership, and replies with AssignedURL.
func PerformHandshakeWithStore(
	ctx context.Context,
	conn net.Conn,
	st store.Store,
	domainRoot string,
) (*protocol.HelloMessage, *store.AuthPrincipal, error) {
	// Close the socket if a client opens TCP to :9000 and never finishes sending HELLO.
	// Clearing the deadline on return matters because the same conn is handed to Yamux
	// for a long-lived session afterward.
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = conn.SetReadDeadline(time.Time{}) }()

	hello, err := protocol.ReadMessage[protocol.HelloMessage](conn)
	if err != nil {
		return nil, nil, fmt.Errorf("handshake read failed: %w", err)
	}

	if hello.Type != protocol.MsgHello {
		errMsg := "invalid handshake: expected HELLO message"
		sendAuthErr(conn, errMsg, true)
		return nil, nil, errors.New(errMsg)
	}

	// Cap DB round trips so a stalled Postgres connection can't park handshake
	// goroutines indefinitely.
	dbCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// 1. Validate API token using SHA-256 digest (raw token is NEVER logged).
	principal, err := st.ValidateToken(dbCtx, hello.Token)
	if err != nil {
		errMsg := "authentication failed: invalid or revoked token"
		sendAuthErr(conn, errMsg, true)
		return nil, nil, fmt.Errorf("%s: %w", errMsg, err)
	}

	// 2. If client omitted DesiredSubdomain, assign a memorable random pet-name.
	if hello.DesiredSubdomain == "" {
		hello.DesiredSubdomain = protocol.GenerateRandomSubdomain()
	}

	// 3. Validate subdomain format & reserved keywords.
	if !isValidSubdomain(hello.DesiredSubdomain) {
		errMsg := fmt.Sprintf("invalid or reserved subdomain '%s': must be 3-30 lowercase alphanumeric chars", hello.DesiredSubdomain)
		sendAuthErr(conn, errMsg, true)
		return nil, nil, errors.New(errMsg)
	}

	// 4. Enforce persistent subdomain ownership (prevents subdomain hijacking).
	if err := st.ClaimSubdomain(dbCtx, hello.DesiredSubdomain, principal.UserID); err != nil {
		if errors.Is(err, store.ErrSubdomainTaken) {
			errMsg := fmt.Sprintf("subdomain '%s' is already owned by another user", hello.DesiredSubdomain)
			sendAuthErr(conn, errMsg, true)
			return nil, nil, errors.New(errMsg)
		}
		errMsg := "internal error claiming subdomain"
		sendAuthErr(conn, errMsg, false)
		return nil, nil, fmt.Errorf("%s: %w", errMsg, err)
	}

	// 5. Reply with AssignedURL + AssignedSubdomain.
	assignedURL := fmt.Sprintf("https://%s.%s", hello.DesiredSubdomain, domainRoot)
	resp := protocol.AuthResponseMessage{
		Type:              protocol.MsgAuthOK,
		Success:           true,
		AssignedURL:       assignedURL,
		AssignedSubdomain: hello.DesiredSubdomain,
		ServerTime:        time.Now().Unix(),
	}
	if err := protocol.WriteMessage(conn, resp); err != nil {
		return nil, nil, fmt.Errorf("failed to send handshake response: %w", err)
	}

	return hello, principal, nil
}

/*
Real-world picture (check-in desk before opening a tunnel):

When a laptop connects to :9000, it must pass four checks before we let it carry
any traffic:
  1. Deadline & HELLO frame: if the caller connects and stalls for 5 seconds, hang up.
  2. Token check: hash the key with SHA-256 and look it up in the store (the raw key
     is never stored or logged). Bad or revoked keys fail with fatal=true so the
     client stops retrying immediately.
  3. Subdomain check: if the user left it blank, pick a readable name like
     "clever-falcon-42". Reject bad characters or reserved names like "admin".
  4. Ownership check: ensure nobody else already owns that subdomain. Only a
     temporary server/DB hiccup returns fatal=false so the client knows to retry.
*/
