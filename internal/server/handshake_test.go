package server

import (
	"context"
	"net"
	"testing"

	"github.com/apoorvslst/go-ngrok/internal/protocol"
	"github.com/apoorvslst/go-ngrok/internal/store"
)

func runHandshakePair(t *testing.T, st store.Store, hello protocol.HelloMessage) (*protocol.AuthResponseMessage, *protocol.HelloMessage, error) {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	type serverRes struct {
		hello *protocol.HelloMessage
		err   error
	}
	done := make(chan serverRes, 1)
	go func() {
		h, _, err := PerformHandshakeWithStore(context.Background(), serverConn, st, "tunnel.dev")
		done <- serverRes{hello: h, err: err}
	}()

	if err := protocol.WriteMessage(clientConn, hello); err != nil {
		t.Fatalf("client write failed: %v", err)
	}
	resp, err := protocol.ReadMessage[protocol.AuthResponseMessage](clientConn)
	if err != nil {
		t.Fatalf("client read failed: %v", err)
	}
	res := <-done
	return resp, res.hello, res.err
}

func TestPerformHandshakeWithStore_RejectsBadAndReservedSubdomains(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	tok, _, _ := st.CreateUserAndToken(ctx, "apoorv@dev.io")

	badSubs := []string{"ab", "-leading", "trailing-", "bad--name", "Bad_Case", "admin", "metrics", "api", "healthz"}
	for _, sub := range badSubs {
		resp, _, err := runHandshakePair(t, st, protocol.HelloMessage{
			Type:             protocol.MsgHello,
			Token:            tok,
			DesiredSubdomain: sub,
		})
		if err == nil || resp.Success || !resp.Fatal {
			t.Fatalf("expected fatal rejection for subdomain %q, got resp=%+v err=%v", sub, resp, err)
		}
	}
}

func TestPerformHandshakeWithStore_AssignsRandomSubdomainWhenBlank(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	tok, _, _ := st.CreateUserAndToken(ctx, "apoorv@dev.io")

	resp, hello, err := runHandshakePair(t, st, protocol.HelloMessage{
		Type:             protocol.MsgHello,
		Token:            tok,
		DesiredSubdomain: "",
	})
	if err != nil || !resp.Success {
		t.Fatalf("expected success for blank subdomain, got resp=%+v err=%v", resp, err)
	}
	if resp.AssignedSubdomain == "" || hello.DesiredSubdomain != resp.AssignedSubdomain {
		t.Fatalf("expected assigned random subdomain, got %+v", resp)
	}
}

func TestPerformHandshakeWithStore_EnforcesOwnershipAndTokenAuth(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	tokA, _, _ := st.CreateUserAndToken(ctx, "alice@dev.io")
	tokB, _, _ := st.CreateUserAndToken(ctx, "bob@dev.io")

	// 1. Alice claims "myapp" -> succeeds
	resp, _, err := runHandshakePair(t, st, protocol.HelloMessage{
		Type:             protocol.MsgHello,
		Token:            tokA,
		DesiredSubdomain: "myapp",
	})
	if err != nil || !resp.Success {
		t.Fatalf("Alice claim failed: resp=%+v err=%v", resp, err)
	}

	// 2. Bob tries to steal "myapp" -> fatal rejection
	resp, _, err = runHandshakePair(t, st, protocol.HelloMessage{
		Type:             protocol.MsgHello,
		Token:            tokB,
		DesiredSubdomain: "myapp",
	})
	if err == nil || resp.Success || !resp.Fatal {
		t.Fatalf("expected fatal ownership rejection for Bob, got resp=%+v err=%v", resp, err)
	}

	// 3. Invalid token -> fatal rejection
	resp, _, err = runHandshakePair(t, st, protocol.HelloMessage{
		Type:             protocol.MsgHello,
		Token:            "tun_live_fake",
		DesiredSubdomain: "other",
	})
	if err == nil || resp.Success || !resp.Fatal {
		t.Fatalf("expected fatal auth rejection for bad token, got resp=%+v err=%v", resp, err)
	}
}
