package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConnectWithOptions_TLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	addr := srv.Listener.Addr().String()

	// 1. Strict TLS mode must reject untrusted self-signed cert
	if _, err := ConnectWithOptions(addr, true, false); err == nil {
		t.Fatalf("expected untrusted cert error when insecureSkipVerify=false")
	}

	// 2. Staging mode (insecureSkipVerify=true) succeeds over TLS
	conn, err := ConnectWithOptions(addr, true, true)
	if err != nil {
		t.Fatalf("expected TLS connection to succeed, got %v", err)
	}
	conn.Close()
}