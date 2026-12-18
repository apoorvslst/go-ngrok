package proxy

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/metrics"
	"github.com/hashicorp/yamux"
)

func TestIsWebSocketRequest(t *testing.T) {
	tests := []struct {
		name       string
		upgrade    string
		connection string
		want       bool
	}{
		{"valid lowercase", "websocket", "upgrade", true},
		{"valid mixed case with keep-alive", "WebSocket", "keep-alive, Upgrade", true},
		{"missing upgrade", "", "Upgrade", false},
		{"missing connection", "websocket", "keep-alive", false},
		{"normal http", "", "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/ws", nil)
			if tc.upgrade != "" {
				req.Header.Set("Upgrade", tc.upgrade)
			}
			if tc.connection != "" {
				req.Header.Set("Connection", tc.connection)
			}
			if got := IsWebSocketRequest(req); got != tc.want {
				t.Fatalf("IsWebSocketRequest() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHandleWebSocketHijack_PipesBidirectionally(t *testing.T) {
	// 1. Create an in-memory Yamux server/client pair over net.Pipe()
	serverSideConn, clientSideConn := net.Pipe()
	defer serverSideConn.Close()
	defer clientSideConn.Close()

	serverSess, err := yamux.Server(serverSideConn, nil)
	if err != nil {
		t.Fatalf("yamux.Server failed: %v", err)
	}
	defer serverSess.Close()

	clientSess, err := yamux.Client(clientSideConn, nil)
	if err != nil {
		t.Fatalf("yamux.Client failed: %v", err)
	}
	defer clientSess.Close()

	// 2. Simulate the laptop side accepting the Yamux stream, replying 101, and echoing "ping" -> "pong"
	go func() {
		stream, err := clientSess.AcceptStream()
		if err != nil {
			return
		}
		defer stream.Close()

		br := bufio.NewReader(stream)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		if !IsWebSocketRequest(req) {
			return
		}

		// Reply with 101 Switching Protocols
		_, _ = stream.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"))

		// Echo frames after upgrade
		buf := make([]byte, 16)
		n, err := br.Read(buf)
		if err == nil && string(buf[:n]) == "ping" {
			_, _ = stream.Write([]byte("pong"))
		}
	}()

	// 3. Boot HTTP server wrapping ResponseWriterWrapper + HandleWebSocketHijack
	var released atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := metrics.NewResponseWriterWrapper(w)
		HandleWebSocketHijack(rw, r, serverSess, "demo", "req-ws-1", func() {
			released.Store(true)
		})
	}))
	defer srv.Close()

	// 4. Dial the HTTP server directly as a visitor and send an Upgrade request
	addr := strings.TrimPrefix(srv.URL, "http://")
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial test server failed: %v", err)
	}

	_, err = io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: demo.tunnel.dev\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	if err != nil {
		t.Fatalf("write upgrade request failed: %v", err)
	}

	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatalf("read 101 response failed: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("expected 101 Switching Protocols, got %d", resp.StatusCode)
	}

	// Verify releaseFn has NOT fired yet while WS is still open
	if released.Load() {
		t.Fatal("releaseFn should not be called while WebSocket is still active")
	}

	// 5. Send "ping" over the hijacked socket and expect "pong" back
	_, _ = io.WriteString(conn, "ping")
	reply := make([]byte, 4)
	if _, err := io.ReadFull(reader, reply); err != nil {
		t.Fatalf("read pong failed: %v", err)
	}
	if string(reply) != "pong" {
		t.Fatalf("expected 'pong', got %q", string(reply))
	}

	// 6. Close visitor socket and verify releaseFn fires cleanly
	_ = conn.Close()
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if released.Load() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected releaseFn to be called after WebSocket closed")
}
