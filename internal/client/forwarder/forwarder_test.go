package forwarder

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/inspector"
)

func TestForwardToLocal_WebSocketWithInspectorActive(t *testing.T) {
	// Ensure the inspector ring buffer is enabled just like cmd/client/cli/http.go.
	prev := GetInspectorStorage()
	SetInspectorStorage(inspector.NewRingBuffer(10))
	defer SetInspectorStorage(prev)

	// Fake local drone telemetry backend speaking HTTP 101 + raw bidirectional frames.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()

		br := bufio.NewReader(conn)
		// Drain the HTTP Upgrade request headers
		for {
			line, readErr := br.ReadString('\n')
			if readErr != nil || line == "\r\n" {
				break
			}
		}

		// Reply 101 Switching Protocols
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"))

		// Echo one live GPS telemetry payload back to the control room
		msg, readErr := br.ReadString('\n')
		if readErr == nil {
			_, _ = conn.Write([]byte("ACK:" + msg))
		}
	}()

	// Simulate the Yamux stream with an in-memory net.Pipe pair.
	clientSide, streamSide := net.Pipe()
	defer clientSide.Close()

	go ForwardToLocal(streamSide, ln.Addr().String())

	_ = clientSide.SetDeadline(time.Now().Add(3 * time.Second))
	upgradeReq := "GET /telemetry HTTP/1.1\r\nHost: drone1.gppdev.xyz\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"
	if _, err := clientSide.Write([]byte(upgradeReq)); err != nil {
		t.Fatalf("write upgrade req: %v", err)
	}

	br := bufio.NewReader(clientSide)
	statusLine, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("read status line: %v", err)
	}
	if !strings.Contains(statusLine, "101 Switching Protocols") {
		t.Fatalf("expected 101 Switching Protocols, got %q", statusLine)
	}
	// Drain response headers
	for {
		line, readErr := br.ReadString('\n')
		if readErr != nil || line == "\r\n" {
			break
		}
	}

	// Verify the pipe STAYED OPEN for live bidirectional frames after 101!
	if _, err := clientSide.Write([]byte("gps:28.6139,77.2090\n")); err != nil {
		t.Fatalf("write telemetry frame: %v", err)
	}
	reply, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("read telemetry ack (pipe closed early?): %v", err)
	}
	if reply != "ACK:gps:28.6139,77.2090\n" {
		t.Fatalf("unexpected telemetry reply: %q", reply)
	}
}
