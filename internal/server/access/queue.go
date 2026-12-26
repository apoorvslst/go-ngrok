package access

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/store"
)

// RequestStatus tracks where a managed-server access request sits in the approval lifecycle.
type RequestStatus string

const (
	StatusPending  RequestStatus = "PENDING"
	StatusApproved RequestStatus = "APPROVED"
	StatusRejected RequestStatus = "REJECTED"
)

var (
	ErrInvalidUsername  = errors.New("username must be 3-30 lowercase letters, digits, or hyphens")
	ErrReservedUsername = errors.New("username is reserved")
	ErrUsernameTaken    = errors.New("username is already requested or claimed")
	ErrInvalidEmail     = errors.New("valid email is required")
	ErrRequestNotFound  = errors.New("access request not found")
	ErrInvalidSecret    = errors.New("invalid poll secret")
	ErrAlreadyDecided   = errors.New("access request has already been decided")
	ErrQueueFull        = errors.New("access request queue is temporarily full")
)

const DefaultMaxPending = 200

var usernameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,28}[a-z0-9]$`)

var reservedUsernames = map[string]bool{
	"admin": true, "api": true, "www": true, "app": true,
	"metrics": true, "healthz": true, "readyz": true, "status": true,
	"tunnel": true, "root": true, "localhost": true, "debug": true,
}

// AccessRequest represents a user's request to use our managed tunnel servers.
type AccessRequest struct {
	ID          string        `json:"id"`
	Username    string        `json:"username"`
	Email       string        `json:"email"`
	Status      RequestStatus `json:"status"`
	Reason      string        `json:"reason,omitempty"`
	UserID      int64         `json:"user_id,omitempty"`
	CreatedAt   time.Time     `json:"created_at"`
	DecidedAt   *time.Time    `json:"decided_at,omitempty"`
	PollSecret  string        `json:"-"` // Never expose in admin listings
	IssuedToken string        `json:"-"` // Returned only to requester with valid PollSecret
}

// AccessQueue manages pending, approved, and rejected managed-access requests safely across goroutines.
type AccessQueue struct {
	mu           sync.RWMutex
	requests     map[string]*AccessRequest // id -> request
	usernames    map[string]string         // username -> active request id (pending or approved)
	maxPending   int
	pendingCount int
}

// NewAccessQueue creates a thread-safe approval queue capped at DefaultMaxPending pending requests.
func NewAccessQueue() *AccessQueue {
	return NewAccessQueueWithLimit(DefaultMaxPending)
}

// NewAccessQueueWithLimit creates a thread-safe approval queue with a custom pending cap.
func NewAccessQueueWithLimit(maxPending int) *AccessQueue {
	if maxPending <= 0 {
		maxPending = DefaultMaxPending
	}
	return &AccessQueue{
		requests:   make(map[string]*AccessRequest),
		usernames:  make(map[string]string),
		maxPending: maxPending,
	}
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidateUsername checks RFC 1123 subdomain rules and reserved system names.
func ValidateUsername(raw string) (string, error) {
	u := strings.ToLower(strings.TrimSpace(raw))
	if !usernameRegex.MatchString(u) || strings.Contains(u, "--") {
		return "", ErrInvalidUsername
	}
	if reservedUsernames[u] {
		return "", ErrReservedUsername
	}
	return u, nil
}

// Submit registers a new PENDING access request with a unique username.
// Returns the created request (including PollSecret for the caller to save).
func (q *AccessQueue) Submit(rawUsername, rawEmail string) (*AccessRequest, string, error) {
	username, err := ValidateUsername(rawUsername)
	if err != nil {
		return nil, "", err
	}

	email := strings.TrimSpace(rawEmail)
	if email == "" || !strings.Contains(email, "@") {
		return nil, "", ErrInvalidEmail
	}

	id, err := randomHex(8)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate request id: %w", err)
	}
	secret, err := randomHex(16)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate poll secret: %w", err)
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.pendingCount >= q.maxPending {
		return nil, "", ErrQueueFull
	}

	if _, taken := q.usernames[username]; taken {
		return nil, "", ErrUsernameTaken
	}

	req := &AccessRequest{
		ID:         id,
		Username:   username,
		Email:      email,
		Status:     StatusPending,
		CreatedAt:  time.Now().UTC(),
		PollSecret: secret,
	}
	q.requests[id] = req
	q.usernames[username] = id
	q.pendingCount++

	copyReq := *req
	return &copyReq, secret, nil
}

// List returns all access requests ordered newest-first (without secrets).
func (q *AccessQueue) List() []AccessRequest {
	q.mu.RLock()
	defer q.mu.RUnlock()

	out := make([]AccessRequest, 0, len(q.requests))
	for _, r := range q.requests {
		cp := *r
		cp.PollSecret = ""
		cp.IssuedToken = ""
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// Approve grants a pending request, mints a real tun_live_... token in Store,
// and reserves the user's unique username as their owned subdomain.
func (q *AccessQueue) Approve(ctx context.Context, requestID string, st store.Store) (*AccessRequest, error) {
	if st == nil {
		return nil, errors.New("token store not configured")
	}

	q.mu.Lock()
	req, ok := q.requests[requestID]
	if !ok {
		q.mu.Unlock()
		return nil, ErrRequestNotFound
	}
	if req.Status != StatusPending {
		q.mu.Unlock()
		return nil, ErrAlreadyDecided
	}
	email := req.Email
	username := req.Username
	q.mu.Unlock()

	// Mint API key and claim the user's unique subdomain outside the queue lock.
	rawToken, userID, err := st.CreateUserAndToken(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("failed to issue token: %w", err)
	}
	if err := st.ClaimSubdomain(ctx, username, userID); err != nil {
		return nil, fmt.Errorf("failed to reserve username subdomain: %w", err)
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	req, ok = q.requests[requestID]
	if !ok {
		return nil, ErrRequestNotFound
	}
	if req.Status != StatusPending {
		return nil, ErrAlreadyDecided
	}

	now := time.Now().UTC()
	req.Status = StatusApproved
	req.UserID = userID
	req.DecidedAt = &now
	req.IssuedToken = rawToken
	if q.pendingCount > 0 {
		q.pendingCount--
	}

	cp := *req
	cp.PollSecret = ""
	cp.IssuedToken = ""
	return &cp, nil
}

// Reject denies a pending request and frees the username so it is not squatted.
func (q *AccessQueue) Reject(requestID, reason string) (*AccessRequest, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	req, ok := q.requests[requestID]
	if !ok {
		return nil, ErrRequestNotFound
	}
	if req.Status != StatusPending {
		return nil, ErrAlreadyDecided
	}

	now := time.Now().UTC()
	req.Status = StatusRejected
	req.Reason = strings.TrimSpace(reason)
	req.DecidedAt = &now
	delete(q.usernames, req.Username)
	if q.pendingCount > 0 {
		q.pendingCount--
	}

	cp := *req
	cp.PollSecret = ""
	cp.IssuedToken = ""
	return &cp, nil
}

// StatusResult is returned to the requester when polling their own request with PollSecret.
type StatusResult struct {
	ID       string        `json:"id"`
	Username string        `json:"username"`
	Status   RequestStatus `json:"status"`
	Reason   string        `json:"reason,omitempty"`
	Token    string        `json:"token,omitempty"`
}

// CheckStatus verifies PollSecret in constant time and returns the request's status
// (including the issued tun_live_... token once approved by admin).
func (q *AccessQueue) CheckStatus(requestID, pollSecret string) (*StatusResult, error) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	req, ok := q.requests[requestID]
	if !ok {
		return nil, ErrRequestNotFound
	}
	if subtle.ConstantTimeCompare([]byte(req.PollSecret), []byte(pollSecret)) != 1 {
		return nil, ErrInvalidSecret
	}

	res := &StatusResult{
		ID:       req.ID,
		Username: req.Username,
		Status:   req.Status,
		Reason:   req.Reason,
	}
	if req.Status == StatusApproved {
		res.Token = req.IssuedToken
	}
	return res, nil
}
