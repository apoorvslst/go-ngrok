package proxy

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/server/registry"
	"github.com/hashicorp/yamux"
)

func TestInjectForwardedHeaders(t *testing.T) {
	incoming := httptest.NewRequest(http.MethodGet, "http://apoorv.tunnel.dev:8080/api", nil)
	incoming.Host = "apoorv.tunnel.dev:8080"
	incoming.RemoteAddr = "203.0.113.5:54321"
	incoming.Header.Set("X-Forwarded-For", "198.51.100.1")
	incoming.Header.Set("X-Forwarded-Proto", "https")

	out := incoming.Clone(incoming.Context())
	injectForwardedHeaders(out, incoming)

	if got := out.Header.Get("X-Forwarded-For"); got != "198.51.100.1, 203.0.113.5" {
		t.Fatalf("X-Forwarded-For = %q, want %q", got, "198.51.100.1, 203.0.113.5")
	}
	if got := out.Header.Get("X-Real-IP"); got != "203.0.113.5" {
		t.Fatalf("X-Real-IP = %q, want %q", got, "203.0.113.5")
	}
	if got := out.Header.Get("X-Forwarded-Proto"); got != "https" {
		t.Fatalf("X-Forwarded-Proto = %q, want %q", got, "https")
	}
	if got := out.Header.Get("X-Forwarded-Host"); got != "apoorv.tunnel.dev:8080" {
		t.Fatalf("X-Forwarded-Host = %q, want %q", got, "apoorv.tunnel.dev:8080")
	}
}

func TestNewTunnelProxy_HTTPAndWebSocketSemaphoreLifecycle(t *testing.T) {
	// 1. Setup in-memory Yamux session pair
	sConn, cConn := net.Pipe()
	defer sConn.Close()
	defer cConn.Close()

	serverSess, err := yamux.Server(sConn, nil)
	if err != nil {
		t.Fatalf("yamux.Server failed: %v", err)
	}
	defer serverSess.Close()

	clientSess, err := yamux.Client(cConn, nil)
	if err != nil {
		t.Fatalf("yamux.Client failed: %v", err)
	}
	defer clientSess.Close()

	// 2. Register tunnel under unique test subdomain
	sub := "proxytestws"
	reg := registry.NewRegistry()
	if err := reg.Register(sub, serverSess, "127.0.0.1:9999", "tok"); err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	// 3. Simulate client accepting streams (handles both HTTP /hello and WS /ws)
	go func() {
		for {
			stream, err := clientSess.AcceptStream()
			if err != nil {
				return
			}
			go func(st net.Conn) {
				defer st.Close()
				br := bufio.NewReader(st)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				if IsWebSocketRequest(req) {
					_, _ = st.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"))
					buf := make([]byte, 4)
					if n, err := br.Read(buf); err == nil && string(buf[:n]) == "ping" {
						_, _ = st.Write([]byte("pong"))
					}
					return
				}
				// Normal HTTP reply echoing X-Forwarded-Host
				body := "host=" + req.Header.Get("X-Forwarded-Host") + " realip=" + req.Header.Get("X-Real-IP")
				_, _ = st.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: " + itoa(len(body)) + "\r\n\r\n" + body))
			}(stream)
		}
	}()

	srv := httptest.NewServer(NewTunnelProxy(reg, "tunnel.dev"))
	defer srv.Close()

	// 4. Test normal HTTP request through proxy
	httpReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/hello", nil)
	httpReq.Host = sub + ".tunnel.dev:8080"
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(httpReq)
	if err != nil {
		t.Fatalf("HTTP request failed: %v", err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	if !strings.Contains(string(bodyBytes), "host="+sub+".tunnel.dev:8080") {
		t.Fatalf("missing X-Forwarded-Host in proxied body: %q", string(bodyBytes))
	}

	sem := GetTunnelSemaphore(sub, 100)
	if sem.InUse() != 0 {
		t.Fatalf("expected semaphore InUse=0 after HTTP request, got %d", sem.InUse())
	}

	// 5. Test WebSocket upgrade holds semaphore while open and releases after close
	addr := strings.TrimPrefix(srv.URL, "http://")
	wsConn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	_, _ = io.WriteString(wsConn, "GET /ws HTTP/1.1\r\nHost: "+sub+".tunnel.dev:8080\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")

	br := bufio.NewReader(wsConn)
	wsResp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("read WS 101 failed: %v", err)
	}
	if wsResp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("expected 101 Switching Protocols, got %d", wsResp.StatusCode)
	}

	if sem.InUse() != 1 {
		t.Fatalf("expected semaphore InUse=1 while WebSocket is open, got %d", sem.InUse())
	}

	_, _ = io.WriteString(wsConn, "ping")
	pong := make([]byte, 4)
	if _, err := io.ReadFull(br, pong); err != nil || string(pong) != "pong" {
		t.Fatalf("expected 'pong', got %q (err=%v)", string(pong), err)
	}

	_ = wsConn.Close()
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if sem.InUse() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected semaphore InUse=0 after WebSocket closed, got %d", sem.InUse())
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
