-- ============================================================================
-- Day 13: PostgreSQL Schema for Tunnel Auth, Subdomain Ownership & Sessions
-- Idempotent SQL ("IF NOT EXISTS") so it can be safely re-run on every boot.
-- ============================================================================

-- 1. USERS TABLE: Stores developer accounts.
-- BIGSERIAL = auto-incrementing 64-bit integer ID (1, 2, 3...).
-- TIMESTAMPTZ = timestamp with timezone (always stored safely in UTC).
CREATE TABLE IF NOT EXISTS users (
    id         BIGSERIAL PRIMARY KEY,
    email      TEXT UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. TOKENS TABLE: Stores ONLY SHA-256 hashes of API keys (never plaintext!).
-- REFERENCES users(id) ON DELETE CASCADE = if a user is deleted, delete their keys too.
-- revoked_at = NULL while active; set to a timestamp if an admin revokes a leaked key.
CREATE TABLE IF NOT EXISTS tokens (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

-- Index on token_hash makes ValidateToken() lookups O(log n) instant even with 1M+ tokens.
CREATE INDEX IF NOT EXISTS idx_tokens_token_hash ON tokens(token_hash);

-- 3. SUBDOMAINS TABLE: Enforces permanent subdomain ownership.
-- name is the PRIMARY KEY (e.g. "rahul") -> guarantees only ONE user can own a name.
CREATE TABLE IF NOT EXISTS subdomains (
    name        TEXT PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reserved_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. TUNNEL_SESSIONS TABLE: Audit & bandwidth log for every client connection.
CREATE TABLE IF NOT EXISTS tunnel_sessions (
    id              BIGSERIAL PRIMARY KEY,
    token_id        BIGINT NOT NULL REFERENCES tokens(id) ON DELETE CASCADE,
    subdomain       TEXT NOT NULL,
    connected_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    disconnected_at TIMESTAMPTZ,
    bytes_in        BIGINT NOT NULL DEFAULT 0,
    bytes_out       BIGINT NOT NULL DEFAULT 0
);

-- Index on subdomain speeds up querying connection history for a specific tunnel.
CREATE INDEX IF NOT EXISTS idx_tunnel_sessions_subdomain ON tunnel_sessions(subdomain);
