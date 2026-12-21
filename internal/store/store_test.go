package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestHashToken_DeterministicAndNotPlaintext(t *testing.T) {
	raw := "tun_live_supersecret123"
	h1 := HashToken(raw)
	h2 := HashToken(raw)

	if h1 != h2 {
		t.Fatalf("expected deterministic hash, got %q vs %q", h1, h2)
	}
	if len(h1) != 64 {
		t.Fatalf("expected 64-char SHA-256 hex digest, got len=%d", len(h1))
	}
	if strings.Contains(h1, raw) {
		t.Fatal("hash must never contain plaintext token")
	}
}

func TestMemoryStore_TokenAuthAndRevocation(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()

	rawTok, userID, err := st.CreateUserAndToken(ctx, "apoorv@dev.io")
	if err != nil {
		t.Fatalf("CreateUserAndToken failed: %v", err)
	}

	// 1. Valid token succeeds
	principal, err := st.ValidateToken(ctx, rawTok)
	if err != nil {
		t.Fatalf("expected valid token, got err: %v", err)
	}
	if principal.UserID != userID || principal.Email != "apoorv@dev.io" {
		t.Fatalf("unexpected principal: %+v", principal)
	}

	// 2. Wrong token fails with ErrInvalidToken
	if _, err := st.ValidateToken(ctx, "tun_live_wrong"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}

	// 3. Revoking token immediately blocks future auth
	if err := st.RevokeToken(ctx, principal.TokenID); err != nil {
		t.Fatalf("RevokeToken failed: %v", err)
	}
	if _, err := st.ValidateToken(ctx, rawTok); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("expected ErrTokenRevoked after revoke, got %v", err)
	}
}

func TestMemoryStore_SubdomainOwnership(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()

	_, userA, _ := st.CreateUserAndToken(ctx, "alice@dev.io")
	_, userB, _ := st.CreateUserAndToken(ctx, "bob@dev.io")

	// Alice claims "myapp" -> succeeds
	if err := st.ClaimSubdomain(ctx, "myapp", userA); err != nil {
		t.Fatalf("Alice should claim free subdomain: %v", err)
	}

	// Alice reclaims "myapp" -> succeeds
	if err := st.ClaimSubdomain(ctx, "myapp", userA); err != nil {
		t.Fatalf("Alice should reclaim her own subdomain: %v", err)
	}

	// Bob tries to hijack "myapp" -> rejected with ErrSubdomainTaken
	if err := st.ClaimSubdomain(ctx, "myapp", userB); !errors.Is(err, ErrSubdomainTaken) {
		t.Fatalf("expected ErrSubdomainTaken when Bob claims Alice's subdomain, got %v", err)
	}
}

func TestMemoryStore_SessionLifecycle(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()

	rawTok, _, _ := st.CreateUserAndToken(ctx, "rahul@dev.io")
	principal, _ := st.ValidateToken(ctx, rawTok)

	sessID, err := st.StartSession(ctx, principal.TokenID, "rahul")
	if err != nil || sessID <= 0 {
		t.Fatalf("StartSession failed: id=%d err=%v", sessID, err)
	}

	if err := st.EndSession(ctx, sessID, 1024, 4096); err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}
}
