# 📅 Day 13 — PostgreSQL Store, SHA-256 Token Auth, Subdomain Ownership & Memorable Names (Odin Project Style)

> **Rule**: Hum code direct inject nahi karenge. Hum batayenge KYA likhna hai, KIS file mein, KAUNSA function, KAUNSA concept pehle samjho. Har ek function tum khud likhoge.
>
> **Apoorv (Server & DB)** = 🔵 | **Gaurav (Client & Provisioning)** = 🟢 | **Both** = ⚪

---

## 🗺️ Day 13 Overview: Eliminating Plaintext Tokens & Subdomain Squatting

Look at `PROBLEM_STATEMENT.md` Sections **12 (Security)** and **14 (Data Model)**:
Right now, every tunnel authenticates with one hardcoded global string:
```go
AuthToken = "dev-secret-token"
```
And anyone who guesses `"apoorv"` or `"admin"` can steal someone else's subdomain when it isn't active—plus when the server restarts, it loses all history.

### Day 13 ka Mission:
Build the **Persistent Auth & Ownership Layer** with zero compromise on speed:
1. **Hash API Tokens with SHA-256**: Raw tokens live ONLY in the developer's laptop config. Postgres stores only `SHA-256(token)` so a database leak reveals zero usable keys!
2. **PostgreSQL 4-Table Schema (`migrations/001_init.sql`)**:
   - `users(id, email, created_at)`
   - `tokens(id, user_id, token_hash, created_at, revoked_at)`
   - `subdomains(name, user_id, reserved_at)`
   - `tunnel_sessions(id, token_id, subdomain, connected_at, disconnected_at, bytes_in, bytes_out)`
3. **Subdomain Sanitization + Ownership Guard**: Enforce `^[a-z0-9-]{3,30}$`, block reserved system names (`admin`, `api`, `www`, `metrics`, `healthz`), prevent User B from claiming a subdomain reserved by User A, AND auto-assign memorable names (`swift-otter-42`) when blank!
4. **Repository Interface (`store.Store`)**: Clean Go interface backed by `PostgresStore` in production and `MemoryStore` for instant unit tests (`go test ./...` runs in <1s even without Postgres running!).

```text
Client Handshake (HELLO: token="tun_live_9f8a...", desired_subdomain="rahul")
       │
       ▼
[ Server PerformHandshake — Apoorv 🔵 ]
  1. Never log raw token! Compute hash = sha256(token)
  2. store.ValidateToken(hash) ──► returns (userID, tokenID) or ErrUnauthorized
  3. Sanitize subdomain:
     ├── Empty?     ──► protocol.GenerateRandomSubdomain() ("swift-otter-42")
     ├── Reserved?  ──► Reject ("admin", "api", "metrics" blocked!)
     └── Invalid?   ──► Reject (must match ^[a-z0-9-]{3,30}$)
  4. store.ClaimOrVerifySubdomain(subdomain, userID)
     ├── Owned by another user? ──► Reject with clear 403 error!
     └── Free or owned by user? ──► Success!
  5. store.StartSession(tokenID, subdomain) ──► records connection in Postgres
       │
       ▼ (On Disconnect)
  store.EndSession(sessionID, bytesIn, bytesOut) ──► persists session bandwidth!
```

---

## 🔵 Step 1: Concept — Why Plaintext DB Tokens Fail & Repository Pattern (Apoorv — 20 min)

### 🧠 Mental Model 1: Hashing vs Storing Plaintext
Suppose an attacker dumps your Postgres `tokens` table via SQL injection or leaked backup:
- **Plaintext tokens**: Attacker immediately connects to every user's tunnel and hijacks webhooks!
- **SHA-256 hashed API tokens** (high-entropy 32-byte random keys like `tun_live_<hex>`):
  - Why SHA-256 instead of bcrypt here? Because user **passwords** are short and guessable (need slow bcrypt), whereas 256-bit cryptographically random API keys have $2^{256}$ possibilities (un-brute-forceable) and need microsecond verification on every reconnect!
  - Even better: compare hashes safely and NEVER print `hello.Token` in any `slog` call!

### 🧠 Mental Model 2: Why a Go `Store` Interface?
If `PerformHandshake()` takes `*sql.DB` directly, every single unit test needs a running Postgres instance.
Instead, define a tiny Go `Store` interface (`internal/store/store.go`). Production wires `*PostgresStore`; unit tests inject `*MemoryStore`!

---

## 🔵 Step 2: Postgres Schema & Migrations (Apoorv — 30 min)

### File: `migrations/001_init.sql`

Write clean idempotent SQL (`CREATE TABLE IF NOT EXISTS ...`) matching `PROBLEM_STATEMENT.md §14`:
- `users`: `id UUID/BIGSERIAL PRIMARY KEY`, `email TEXT UNIQUE NOT NULL`, `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- `tokens`: `id BIGSERIAL PRIMARY KEY`, `user_id ... REFERENCES users(id)`, `token_hash TEXT UNIQUE NOT NULL`, `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `revoked_at TIMESTAMPTZ`
- `subdomains`: `name TEXT PRIMARY KEY`, `user_id ... REFERENCES users(id)`, `reserved_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- `tunnel_sessions`: `id UUID/BIGSERIAL PRIMARY KEY`, `token_id ... REFERENCES tokens(id)`, `subdomain TEXT NOT NULL`, `connected_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `disconnected_at TIMESTAMPTZ`, `bytes_in BIGINT NOT NULL DEFAULT 0`, `bytes_out BIGINT NOT NULL DEFAULT 0`
- Add helpful indexes on `tokens(token_hash)` and `tunnel_sessions(subdomain)`.

---

## 🔵 Step 3: Repository Interface, `PostgresStore` & `MemoryStore` (Apoorv — 60 min)

### Files:
- `internal/store/store.go` — Interfaces & domain errors (`ErrInvalidToken`, `ErrTokenRevoked`, `ErrSubdomainTaken`)
- `internal/store/memory.go` — Thread-safe `sync.RWMutex` in-memory implementation (supports optional fallback mode when `--dsn` is omitted in quick local testing!)
- `internal/store/postgres.go` — Real Postgres implementation using `github.com/jackc/pgx/v5/pgxpool` (or `database/sql` + `pgx/v5/stdlib`)

### Core Interface Design (`internal/store/store.go`):
```go
package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

type AuthPrincipal struct {
	UserID  int64
	TokenID int64
	Email   string
}

type Store interface {
	ValidateToken(ctx context.Context, rawToken string) (*AuthPrincipal, error)
	ClaimSubdomain(ctx context.Context, subdomain string, userID int64) error
	StartSession(ctx context.Context, tokenID int64, subdomain string) (int64, error)
	EndSession(ctx context.Context, sessionID int64, bytesIn, bytesOut int64) error
	CreateUserAndToken(ctx context.Context, email string) (rawToken string, userID int64, err error)
	RevokeToken(ctx context.Context, tokenID int64) error
}

// HashToken returns lowercase hex SHA-256 digest of a raw token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
```

### ⚠️ Subtle Ownership Trap to Get Right:
Look carefully at `ClaimSubdomain(ctx, subdomain, userID)`:
- Use SQL `INSERT INTO subdomains (name, user_id) VALUES ($1, $2) ON CONFLICT (name) DO NOTHING` or check inside a **transaction**:
  - If `name` doesn't exist yet $\rightarrow$ reserve it for `userID`! Succeeds.
  - If `name` already exists AND `existing.user_id == userID` $\rightarrow$ user owns this subdomain! Allow!
  - If `name` already exists AND `existing.user_id != userID` $\rightarrow$ return `ErrSubdomainTaken`!
- Note also: **ephemeral random subdomains** (generated when user didn't pass `--subdomain`) shouldn't permanently pollute `subdomains` table forever (or mark them non-reserved / only persist `--name` claimed subdomains, or allow ephemeral reclaim after session ends). Think through that tradeoff cleanly!

---

## 🔵 Step 4: Hardened Handshake, Validation & Session Persistence (Apoorv — 45 min)

### Files: `internal/server/handshake.go`, `internal/server/listener.go`, `internal/server/registry/registry.go`

1. **Sanitize & Block Reserved Keywords (`handshake.go`)**:
   - Strict regex (`^[a-z0-9-]{3,30}$`) + disallow leading/trailing hyphen (`-rahul` or `rahul-`) or `--`.
   - Block reserved keywords (`admin`, `api`, `www`, `app`, `metrics`, `healthz`, `readyz`, `status`, `tunnel`, `root`, `localhost`, `debug`).
2. **Dynamic Random Subdomain Assignment**:
   - When `hello.DesiredSubdomain == ""`: server picks an unused name via `protocol.GenerateRandomSubdomain()` (retrying a few times on collision), attaches it to `hello.DesiredSubdomain`, and sends back `AssignedURL` in `AuthResponseMessage`!
   - Also check how `AuthResponseMessage` conveys fatal auth errors vs transient errors so the client knows *not* to spin endlessly on a revoked token!
3. **Wire Store into `listener.go`**:
   - Authenticate via `store.ValidateToken(ctx, hello.Token)` (timeout `5s`).
   - Save `UserID` / `OwnerID` in `registry.Tunnel` alongside `Token` hash so `Reattach` & `GracePeriod` respect user ownership securely!
   - Record session open (`sessionID, _ := st.StartSession(...)`) and `defer st.EndSession(sessionID, bytesIn, bytesOut)` when the tunnel closes!

---

## 🟢 Step 5: Memorable Random Names & Fatal vs Transient Handshake UX (Gaurav — 50 min)

### Files: `internal/protocol/names.go`, `internal/protocol/messages.go`, `internal/client/handshake.go`, `internal/client/reconnect.go`

### 5A. Memorable Subdomain Generator (`internal/protocol/names.go`)
- Implement `GenerateRandomSubdomain() string` using `crypto/rand` (NOT weak unseeded `math/rand`!) combining adjectives + animals + 2-digit number (e.g. `clever-falcon-42`), guaranteed to satisfy `^[a-z0-9-]{3,30}$`.
- Write unit test verifying uniqueness across 1,000 generated names and strict regex compliance!

### 5B. Assigned Subdomain Sync (`messages.go` & Client)
- Add `AssignedSubdomain string \`json:"assigned_subdomain,omitempty"\`` (and optional `Fatal bool \`json:"fatal,omitempty"\``) to `AuthResponseMessage`.
- When user omits `--subdomain` on the client, client receives `resp.AssignedSubdomain` from server and displays **the real assigned subdomain** in `TerminalDashboard`!

### 5C. Don't Retry Fatal Auth Errors Forever (`reconnect.go`)!
Think about this UX flaw:
Suppose a developer types a wrong/revoked API token (`-token wrong-key`).
- Right now, `RetryWithBackoff` catches `"rejected: invalid token"` and retries **forever** every 15 seconds!
- Fix: Introduce a sentinel wrapper `PermanentError` (e.g. `ErrAuthRejected`, `ErrSubdomainOwned`). Update `RetryWithBackoff` to inspect `errors.Is(err, ErrPermanent)` and **abort immediately** with a clean, helpful terminal error message instead of looping blindly!

---

## 🟢 Step 6: Admin Token Generator & Database Seeder CLI (Gaurav — 40 min)

### File: `cmd/tunnel-admin/main.go` (or `admin` subcommand)

How do you actually create a user & hashed token in Postgres without manually computing SHA-256 hashes in psql?

**Build a clean admin helper tool:**
```bash
# Migrate schema & issue a hashed API key:
go run cmd/tunnel-admin/main.go create-user --email apoorv@dev.io --dsn "postgres://..."
```
**What it does:**
1. Runs `migrations/001_init.sql` (or checks schema).
2. Creates user record in Postgres (or looks up existing email).
3. Generates cryptographically random API key (`tun_live_<32_random_bytes_hex>`).
4. Saves ONLY `store.HashToken(rawKey)` into `tokens` table!
5. Prints clear one-time output:
   ```text
   ✅ User created: apoorv@dev.io (id=1)
   🔑 API Token (SAVE THIS NOW — never shown again!):
      tun_live_8b2c4e...
   ```
6. Supports `revoke-token --id <token_id>` and `list-tunnels` for admin operations!

---

## ⚪ Step 7: Integration Tests & Security Verification (Both)

1. **`internal/store/store_test.go`**:
   - Test `HashToken` determinism & zero plaintext persistence.
   - Test `ClaimSubdomain` (same user re-claim = OK, different user = `ErrSubdomainTaken`).
   - Test `RevokeToken` blocks subsequent `ValidateToken` immediately.
2. **`internal/server/handshake_test.go`**:
   - Blocked reserved keywords (`admin`, `metrics`, `api`) return structured `MsgAuthErr`.
   - Invalid regex (`ab`, `Bad_Name`, `-leading`) rejected cleanly.
   - Empty `DesiredSubdomain` returns server-assigned memorable name cleanly.
3. **`internal/client/reconnect_test.go`**:
   - Permanent error (`ErrPermanent`) returns on attempt #1 without backoff sleep!
4. **Live Postgres Test (local Docker Postgres container):**
   - Start Postgres, create 2 users (`apoorv`, `gaurav`), claim `demo` with Apoorv's token, verify Gaurav gets rejected trying to claim `demo`!
