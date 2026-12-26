package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore implements Store backed by a PostgreSQL connection pool (pgxpool).
// Using a pool safely shares multiple DB connections across thousands of goroutines.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore connects to PostgreSQL using dsn and verifies connectivity with Ping.
func NewPostgresStore(ctx context.Context, dsn string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

// Close releases all pooled database connections cleanly on server shutdown.
func (p *PostgresStore) Close() {
	if p.pool != nil {
		p.pool.Close()
	}
}

// ValidateToken hashes rawToken with SHA-256 and looks up its owner & revocation status.
func (p *PostgresStore) ValidateToken(ctx context.Context, rawToken string) (*AuthPrincipal, error) {
	if rawToken == "" {
		return nil, ErrInvalidToken
	}

	hash := HashToken(rawToken) // Never query or log plaintext tokens

	var (
		principal AuthPrincipal
		revokedAt *time.Time
	)
	err := p.pool.QueryRow(ctx, `
		SELECT t.id, t.user_id, u.email, t.revoked_at
		FROM tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1
	`, hash).Scan(&principal.TokenID, &principal.UserID, &principal.Email, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidToken
		}
		return nil, fmt.Errorf("validate token query failed: %w", err)
	}

	if revokedAt != nil {
		return nil, ErrTokenRevoked
	}

	return &principal, nil
}

// ClaimSubdomain atomically claims subdomain for userID, or verifies existing ownership.
func (p *PostgresStore) ClaimSubdomain(ctx context.Context, subdomain string, userID int64) error {
	// If two developers request "demo" at the exact same millisecond, Postgres's
	// PRIMARY KEY constraint lets only one INSERT win and silently skips the other
	// (no error, no half-written state). We then read back who owns the row.
	_, err := p.pool.Exec(ctx, `
		INSERT INTO subdomains (name, user_id)
		VALUES ($1, $2)
		ON CONFLICT (name) DO NOTHING
	`, subdomain, userID)
	if err != nil {
		return fmt.Errorf("claim subdomain insert failed: %w", err)
	}

	// Verify who owns the row (either us from above, or whoever claimed it earlier).
	var ownerID int64
	err = p.pool.QueryRow(ctx, `SELECT user_id FROM subdomains WHERE name = $1`, subdomain).Scan(&ownerID)
	if err != nil {
		return fmt.Errorf("claim subdomain lookup failed: %w", err)
	}
	if ownerID != userID {
		return ErrSubdomainTaken
	}
	return nil
}

// StartSession inserts a new active tunnel session row and returns its generated ID.
func (p *PostgresStore) StartSession(ctx context.Context, tokenID int64, subdomain string) (int64, error) {
	var sessionID int64
	err := p.pool.QueryRow(ctx, `
		INSERT INTO tunnel_sessions (token_id, subdomain)
		VALUES ($1, $2)
		RETURNING id
	`, tokenID, subdomain).Scan(&sessionID)
	if err != nil {
		return 0, fmt.Errorf("start session failed: %w", err)
	}
	return sessionID, nil
}

// EndSession records disconnection timestamp and bandwidth counters on tunnel close.
func (p *PostgresStore) EndSession(ctx context.Context, sessionID int64, bytesIn, bytesOut int64) error {
	_, err := p.pool.Exec(ctx, `
		UPDATE tunnel_sessions
		SET disconnected_at = NOW(), bytes_in = $2, bytes_out = $3
		WHERE id = $1
	`, sessionID, bytesIn, bytesOut)
	if err != nil {
		return fmt.Errorf("end session failed: %w", err)
	}
	return nil
}

// CreateUserAndToken creates (or reuses) a user by email and issues a new SHA-256 hashed API key.
func (p *PostgresStore) CreateUserAndToken(ctx context.Context, email string) (string, int64, error) {
	rawToken, err := GenerateRawToken()
	if err != nil {
		return "", 0, err
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("begin tx failed: %w", err)
	}
	// Rollback is a safe no-op once tx.Commit succeeds; if anything fails earlier
	// (e.g. token insert fails), we never leave an orphan user row behind.
	defer func() { _ = tx.Rollback(ctx) }()

	var userID int64
	// DO UPDATE is a no-op write that lets RETURNING id still hand back the existing
	// user's id when the email already exists (plain DO NOTHING returns no row).
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email) VALUES ($1)
		ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
		RETURNING id
	`, email).Scan(&userID)
	if err != nil {
		return "", 0, fmt.Errorf("upsert user failed: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO tokens (user_id, token_hash) VALUES ($1, $2)
	`, userID, HashToken(rawToken))
	if err != nil {
		return "", 0, fmt.Errorf("insert token failed: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", 0, fmt.Errorf("commit tx failed: %w", err)
	}
	return rawToken, userID, nil
}

// RevokeToken soft-revokes an API key by stamping revoked_at instead of deleting
// the row, keeping historical audit records in tunnel_sessions intact.
func (p *PostgresStore) RevokeToken(ctx context.Context, tokenID int64) error {
	tag, err := p.pool.Exec(ctx, `
		UPDATE tokens SET revoked_at = NOW() WHERE id = $1 AND revoked_at IS NULL
	`, tokenID)
	if err != nil {
		return fmt.Errorf("revoke token failed: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidToken
	}
	return nil
}

// ListTokens returns token metadata (never raw tokens or hashes) for admin dashboards.
func (p *PostgresStore) ListTokens(ctx context.Context) ([]TokenInfo, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT t.id, t.user_id, u.email, t.created_at, t.revoked_at
		FROM tokens t
		JOIN users u ON u.id = t.user_id
		ORDER BY t.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list tokens query failed: %w", err)
	}
	defer rows.Close()

	out := make([]TokenInfo, 0)
	for rows.Next() {
		var item TokenInfo
		if err := rows.Scan(&item.ID, &item.UserID, &item.Email, &item.CreatedAt, &item.RevokedAt); err != nil {
			return nil, fmt.Errorf("list tokens scan failed: %w", err)
		}
		item.Active = item.RevokedAt == nil
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tokens rows error: %w", err)
	}
	return out, nil
}

/*
Real-world picture (why Postgres is designed this way):

Think of this database as a locked ledger rather than a password notebook:
  - Tokens are stored only as SHA-256 hashes, so even a full DB leak does not hand
    attackers usable API keys.
  - Subdomain claiming relies on Postgres's PRIMARY KEY with ON CONFLICT DO NOTHING,
    so two users racing for "demo" at the same instant can never overwrite each other.
  - Revoking a token sets revoked_at instead of deleting the row, locking the key out
    immediately while keeping past connection logs in tunnel_sessions intact.
  - A connection pool (pgxpool) reuses DB connections across goroutines instead of
    paying a fresh TCP/TLS setup cost on every handshake.
*/
