package store

import (
	"context"      // Carries cancellation & DB query deadlines
	"crypto/rand"  // Cryptographically secure random bytes for generating API tokens
	"crypto/sha256" // One-way cryptographic hash (turns raw tokens into fixed 64-char hex fingerprints)
	"encoding/hex" // Converts raw bytes to/from readable hexadecimal strings
	"errors"       // Sentinel error values for callers to match with errors.Is()
	"time"         // Timestamps for token metadata listings
)

// Sentinel errors allow callers (like PerformHandshake) to tell the difference
// between an invalid/revoked key and someone else owning a subdomain.
var (
	ErrInvalidToken   = errors.New("invalid API token")
	ErrTokenRevoked   = errors.New("API token has been revoked")
	ErrSubdomainTaken = errors.New("subdomain is already owned by another user")
)

// AuthPrincipal identifies the authenticated user and token after ValidateToken succeeds.
type AuthPrincipal struct {
	UserID  int64  // Database ID of the developer account
	TokenID int64  // Specific API key ID used for this connection
	Email   string // Developer email (for logging/audit, never secrets)
}

// TokenInfo exposes safe metadata about an issued API key for admin dashboards.
// Raw tokens and SHA-256 hashes are intentionally never included.
type TokenInfo struct {
	ID        int64      `json:"id"`
	UserID    int64      `json:"user_id"`
	Email     string     `json:"email"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	Active    bool       `json:"active"`
}

// TokenLister is an optional Store capability used by the admin JSON API
// to list token metadata without breaking minimal Store implementations.
type TokenLister interface {
	ListTokens(ctx context.Context) ([]TokenInfo, error)
}

// Store defines the Repository interface for auth, subdomain ownership, and session logs.
// Using an interface lets production run on PostgresStore while unit tests and quick
// local runs use MemoryStore with zero code changes in Handshake or Listener!
type Store interface {
	// ValidateToken hashes rawToken with SHA-256 and checks if an active, non-revoked token matches.
	ValidateToken(ctx context.Context, rawToken string) (*AuthPrincipal, error)

	// ClaimSubdomain reserves subdomain for userID if free, allows if already owned by userID,
	// or returns ErrSubdomainTaken if owned by a different user.
	ClaimSubdomain(ctx context.Context, subdomain string, userID int64) error

	// StartSession records a new active tunnel connection and returns its session ID.
	StartSession(ctx context.Context, tokenID int64, subdomain string) (int64, error)

	// EndSession marks a session disconnected and persists total bytes transferred.
	EndSession(ctx context.Context, sessionID int64, bytesIn, bytesOut int64) error

	// CreateUserAndToken creates (or reuses) a user by email and issues a brand-new raw API key.
	// Only the SHA-256 hash is stored; the caller must show rawToken to the user once.
	CreateUserAndToken(ctx context.Context, email string) (rawToken string, userID int64, err error)

	// RevokeToken marks a token as revoked so future handshakes with it are rejected immediately.
	RevokeToken(ctx context.Context, tokenID int64) error
}

// HashToken returns the lowercase hex SHA-256 digest of a raw API token.
// Because SHA-256 is one-way, leaking the database never exposes raw tokens.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// GenerateRawToken creates a high-entropy 256-bit API key prefixed with "tun_live_".
func GenerateRawToken() (string, error) {
	b := make([]byte, 32) // 32 bytes = 256 bits of entropy (impossible to brute-force)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "tun_live_" + hex.EncodeToString(b), nil
}
