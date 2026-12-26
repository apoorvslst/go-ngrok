package access

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/apoorvslst/go-ngrok/internal/store"
)

func TestAccessQueue_SubmitApproveAndPoll(t *testing.T) {
	q := NewAccessQueue()
	mem := store.NewMemoryStore()

	// 1. Submit request with unique username
	req, secret, err := q.Submit("rahul", "rahul@dev.io")
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if req.Status != StatusPending {
		t.Fatalf("expected PENDING, got %s", req.Status)
	}

	// 2. Duplicate username must be blocked while pending
	if _, _, err := q.Submit("rahul", "other@dev.io"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}

	// 3. Wrong poll secret must be rejected
	if _, err := q.CheckStatus(req.ID, "wrong-secret"); !errors.Is(err, ErrInvalidSecret) {
		t.Fatalf("expected ErrInvalidSecret, got %v", err)
	}

	// 4. Before approval, token must be empty
	stBefore, err := q.CheckStatus(req.ID, secret)
	if err != nil {
		t.Fatalf("CheckStatus before approval failed: %v", err)
	}
	if stBefore.Status != StatusPending || stBefore.Token != "" {
		t.Fatalf("expected PENDING with empty token, got %+v", stBefore)
	}

	// 5. Admin approves -> mints tun_live_... token and claims subdomain
	approved, err := q.Approve(context.Background(), req.ID, mem)
	if err != nil {
		t.Fatalf("Approve failed: %v", err)
	}
	if approved.Status != StatusApproved {
		t.Fatalf("expected APPROVED, got %s", approved.Status)
	}

	// 6. Requester polls and receives the issued API key
	stAfter, err := q.CheckStatus(req.ID, secret)
	if err != nil {
		t.Fatalf("CheckStatus after approval failed: %v", err)
	}
	if stAfter.Status != StatusApproved || !strings.HasPrefix(stAfter.Token, "tun_live_") {
		t.Fatalf("expected APPROVED with tun_live_ token, got %+v", stAfter)
	}

	// 7. Issued token must actually authenticate against Store!
	principal, err := mem.ValidateToken(context.Background(), stAfter.Token)
	if err != nil {
		t.Fatalf("issued token failed ValidateToken: %v", err)
	}
	if principal.Email != "rahul@dev.io" {
		t.Errorf("expected principal email rahul@dev.io, got %s", principal.Email)
	}
}

func TestAccessQueue_RejectReleasesUsername(t *testing.T) {
	q := NewAccessQueue()

	req, secret, err := q.Submit("alice", "alice@dev.io")
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}

	if _, err := q.Reject(req.ID, "not in beta list"); err != nil {
		t.Fatalf("Reject failed: %v", err)
	}

	st, err := q.CheckStatus(req.ID, secret)
	if err != nil {
		t.Fatalf("CheckStatus failed: %v", err)
	}
	if st.Status != StatusRejected || st.Token != "" {
		t.Fatalf("expected REJECTED with no token, got %+v", st)
	}

	// Username should now be free again
	if _, _, err := q.Submit("alice", "alice2@dev.io"); err != nil {
		t.Fatalf("expected rejected username to be reusable, got %v", err)
	}
}

func TestValidateUsername(t *testing.T) {
	if _, err := ValidateUsername("admin"); !errors.Is(err, ErrReservedUsername) {
		t.Errorf("expected ErrReservedUsername for admin, got %v", err)
	}
	if _, err := ValidateUsername("ab"); !errors.Is(err, ErrInvalidUsername) {
		t.Errorf("expected ErrInvalidUsername for short name, got %v", err)
	}
	if got, err := ValidateUsername("  Gaurav-01  "); err != nil || got != "gaurav-01" {
		t.Errorf("expected gaurav-01, got %q err=%v", got, err)
	}
}

func TestAccessQueue_MaxPendingLimit(t *testing.T) {
	q := NewAccessQueueWithLimit(2)

	r1, _, err := q.Submit("user1", "u1@dev.io")
	if err != nil {
		t.Fatalf("expected user1 to succeed, got %v", err)
	}
	if _, _, err := q.Submit("user2", "u2@dev.io"); err != nil {
		t.Fatalf("expected user2 to succeed, got %v", err)
	}
	// 3rd pending request must be blocked with ErrQueueFull
	if _, _, err := q.Submit("user3", "u3@dev.io"); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("expected ErrQueueFull when limit reached, got %v", err)
	}

	// Rejecting one request frees a pending slot
	if _, err := q.Reject(r1.ID, "spam"); err != nil {
		t.Fatalf("reject failed: %v", err)
	}
	if _, _, err := q.Submit("user3", "u3@dev.io"); err != nil {
		t.Fatalf("expected user3 to succeed after slot freed, got %v", err)
	}
}
