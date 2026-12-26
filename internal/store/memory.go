package store

import (
	"context"
	"sync" // RWMutex protects concurrent map access across goroutines
	"time"
)

type memUser struct {
	id        int64
	email     string
	createdAt time.Time
}

type memToken struct {
	id        int64
	userID    int64
	tokenHash string
	createdAt time.Time
	revokedAt *time.Time // nil = active; non-nil = revoked
}

type memSession struct {
	id             int64
	tokenID        int64
	subdomain      string
	connectedAt    time.Time
	disconnectedAt *time.Time
	bytesIn        int64
	bytesOut       int64
}

// MemoryStore is a thread-safe in-memory implementation of Store.
// Used for fast unit tests (without Postgres) and zero-setup local development.
type MemoryStore struct {
	mu            sync.RWMutex
	nextUserID    int64
	nextTokenID   int64
	nextSessionID int64

	usersByID    map[int64]*memUser
	usersByEmail map[string]*memUser
	tokensByHash map[string]*memToken
	tokensByID   map[int64]*memToken
	subdomains   map[string]int64 // subdomain -> owner userID
	sessions     map[int64]*memSession
}

// NewMemoryStore initializes an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		usersByID:    make(map[int64]*memUser),
		usersByEmail: make(map[string]*memUser),
		tokensByHash: make(map[string]*memToken),
		tokensByID:   make(map[int64]*memToken),
		subdomains:   make(map[string]int64),
		sessions:     make(map[int64]*memSession),
	}
}

// SeedStaticToken registers a known dev token (e.g. "dev-secret-token") under a default
// user so local development works out of the box without running migrations.
func (m *MemoryStore) SeedStaticToken(email, rawToken string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.usersByEmail[email]
	if !exists {
		m.nextUserID++
		u = &memUser{id: m.nextUserID, email: email, createdAt: time.Now().UTC()}
		m.usersByID[u.id] = u
		m.usersByEmail[email] = u
	}

	hash := HashToken(rawToken) // Even in memory, only store the SHA-256 hash!
	if _, ok := m.tokensByHash[hash]; !ok {
		m.nextTokenID++
		tok := &memToken{
			id:        m.nextTokenID,
			userID:    u.id,
			tokenHash: hash,
			createdAt: time.Now().UTC(),
		}
		m.tokensByHash[hash] = tok
		m.tokensByID[tok.id] = tok
	}
	return u.id, nil
}

// ValidateToken hashes rawToken and verifies it exists and has not been revoked.
func (m *MemoryStore) ValidateToken(ctx context.Context, rawToken string) (*AuthPrincipal, error) {
	if rawToken == "" {
		return nil, ErrInvalidToken
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	tok, ok := m.tokensByHash[HashToken(rawToken)]
	if !ok {
		return nil, ErrInvalidToken
	}
	if tok.revokedAt != nil {
		return nil, ErrTokenRevoked
	}

	u := m.usersByID[tok.userID]
	email := ""
	if u != nil {
		email = u.email
	}

	return &AuthPrincipal{
		UserID:  tok.userID,
		TokenID: tok.id,
		Email:   email,
	}, nil
}

// ClaimSubdomain reserves subdomain for userID if unclaimed, or verifies ownership if already claimed.
func (m *MemoryStore) ClaimSubdomain(ctx context.Context, subdomain string, userID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if ownerID, exists := m.subdomains[subdomain]; exists {
		if ownerID != userID {
			return ErrSubdomainTaken
		}
		return nil // Same owner reclaiming their own subdomain -> allowed!
	}

	m.subdomains[subdomain] = userID
	return nil
}

// StartSession logs a new tunnel connection and returns its session ID.
func (m *MemoryStore) StartSession(ctx context.Context, tokenID int64, subdomain string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextSessionID++
	id := m.nextSessionID
	m.sessions[id] = &memSession{
		id:          id,
		tokenID:     tokenID,
		subdomain:   subdomain,
		connectedAt: time.Now().UTC(),
	}
	return id, nil
}

// EndSession records disconnection time and bandwidth counters for a tunnel session.
func (m *MemoryStore) EndSession(ctx context.Context, sessionID int64, bytesIn, bytesOut int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if sess, ok := m.sessions[sessionID]; ok {
		now := time.Now().UTC()
		sess.disconnectedAt = &now
		sess.bytesIn = bytesIn
		sess.bytesOut = bytesOut
	}
	return nil
}

// CreateUserAndToken creates (or reuses) a user and returns a newly generated raw API token.
func (m *MemoryStore) CreateUserAndToken(ctx context.Context, email string) (string, int64, error) {
	rawToken, err := GenerateRawToken()
	if err != nil {
		return "", 0, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.usersByEmail[email]
	if !exists {
		m.nextUserID++
		u = &memUser{id: m.nextUserID, email: email, createdAt: time.Now().UTC()}
		m.usersByID[u.id] = u
		m.usersByEmail[email] = u
	}

	m.nextTokenID++
	tok := &memToken{
		id:        m.nextTokenID,
		userID:    u.id,
		tokenHash: HashToken(rawToken),
		createdAt: time.Now().UTC(),
	}
	m.tokensByHash[tok.tokenHash] = tok
	m.tokensByID[tok.id] = tok

	return rawToken, u.id, nil
}

// RevokeToken marks a token as revoked so subsequent ValidateToken calls fail with ErrTokenRevoked.
func (m *MemoryStore) RevokeToken(ctx context.Context, tokenID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tok, ok := m.tokensByID[tokenID]
	if !ok {
		return ErrInvalidToken
	}
	now := time.Now().UTC()
	tok.revokedAt = &now
	return nil
}

// ListTokens returns token metadata (never raw tokens or hashes) ordered by token ID.
func (m *MemoryStore) ListTokens(ctx context.Context) ([]TokenInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]TokenInfo, 0, len(m.tokensByID))
	for id := int64(1); id <= m.nextTokenID; id++ {
		tok, ok := m.tokensByID[id]
		if !ok {
			continue
		}
		email := ""
		if u := m.usersByID[tok.userID]; u != nil {
			email = u.email
		}
		var revokedCopy *time.Time
		if tok.revokedAt != nil {
			t := *tok.revokedAt
			revokedCopy = &t
		}
		out = append(out, TokenInfo{
			ID:        tok.id,
			UserID:    tok.userID,
			Email:     email,
			CreatedAt: tok.createdAt,
			RevokedAt: revokedCopy,
			Active:    tok.revokedAt == nil,
		})
	}
	return out, nil
}
