package proxy

import (
	"io"       // High-speed byte piping via io.Copy
	"log/slog" // Structured key-value logging
	"net/http" // HTTP request/response types & http.Hijacker
	"strings"  // Case-insensitive header inspection

	"github.com/hashicorp/yamux" // Multiplexed virtual stream session
)

// IsWebSocketRequest checks whether an incoming HTTP request is asking to
// upgrade the connection to a live WebSocket ("Upgrade: websocket").
func IsWebSocketRequest(r *http.Request) bool {
	hasUpgradeWS := false
	for _, h := range r.Header["Upgrade"] {
		if strings.EqualFold(strings.TrimSpace(h), "websocket") {
			hasUpgradeWS = true
			break
		}
	}

	hasConnUpgrade := false
	for _, h := range r.Header["Connection"] {
		if strings.Contains(strings.ToLower(h), "upgrade") {
			hasConnUpgrade = true
			break
		}
	}

	return hasUpgradeWS && hasConnUpgrade
}

// HandleWebSocketHijack intercepts a WebSocket upgrade request, hijacks the
// visitor's raw TCP socket, opens a Yamux virtual stream, and pipes bytes both ways.
//
// Returns true if it handled the request (caller must skip ReverseProxy).
// releaseFn is invoked once when the WebSocket closes (or fails to start), keeping
// the StreamSemaphore slot and ActiveStreams gauge accurate for the full WS lifetime.
func HandleWebSocketHijack(
	w http.ResponseWriter,
	r *http.Request,
	session *yamux.Session,
	subdomain string,
	reqID string,
	releaseFn func(),
) bool {
	if !IsWebSocketRequest(r) {
		return false // Normal HTTP request -> let ReverseProxy handle it
	}

	slog.Info("upgrading request to websocket over yamux",
		"subdomain", subdomain,
		"request_id", reqID,
		"path", r.URL.Path,
	)

	// 1. Open a new virtual Yamux stream to the developer's laptop
	stream, err := session.OpenStream()
	if err != nil {
		slog.Error("failed to open yamux stream for websocket", "subdomain", subdomain, "request_id", reqID, "err", err)
		http.Error(w, "502 Bad Gateway: tunnel unable to open stream", http.StatusBadGateway)
		if releaseFn != nil {
			releaseFn()
		}
		return true
	}

	// 2. Ask Go's ResponseWriter (via ResponseWriterWrapper.Hijack) to hand over the raw TCP socket
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		slog.Error("response writer does not support hijacking", "subdomain", subdomain, "request_id", reqID)
		http.Error(w, "500 Internal Server Error: hijacking unsupported", http.StatusInternalServerError)
		_ = stream.Close()
		if releaseFn != nil {
			releaseFn()
		}
		return true
	}

	clientConn, brw, err := hijacker.Hijack()
	if err != nil {
		slog.Error("websocket hijack failed", "subdomain", subdomain, "request_id", reqID, "err", err)
		http.Error(w, "500 Internal Server Error: hijack failed", http.StatusInternalServerError)
		_ = stream.Close()
		if releaseFn != nil {
			releaseFn()
		}
		return true
	}

	// 3. Run the long-lived bidirectional pipe in a background goroutine.
	// Once Hijack() succeeds, http.Server steps out (and cancels r.Context() when ServeHTTP
	// returns), so this goroutine owns closing both sockets and calling releaseFn().
	go func() {
		defer clientConn.Close()
		defer stream.Close()
		if releaseFn != nil {
			defer releaseFn()
		}

		// Forward the initial HTTP Upgrade handshake (e.g. GET /ws + Sec-WebSocket-Key)
		if err := r.Write(stream); err != nil {
			slog.Error("failed to write websocket upgrade request to stream", "subdomain", subdomain, "request_id", reqID, "err", err)
			return
		}

		// Flush any extra bytes Go's HTTP reader already buffered ahead in brw
		if brw != nil && brw.Reader.Buffered() > 0 {
			buffered := make([]byte, brw.Reader.Buffered())
			if n, readErr := brw.Read(buffered); readErr == nil && n > 0 {
				_, _ = stream.Write(buffered[:n])
			}
		}

		// 4. Bidirectional raw pipe: Visitor <-> Yamux Stream
		errChan := make(chan error, 2)
		go func() {
			_, e := io.Copy(stream, clientConn) // Visitor -> Laptop
			errChan <- e
		}()
		go func() {
			_, e := io.Copy(clientConn, stream) // Laptop -> Visitor
			errChan <- e
		}()

		<-errChan
	}()

	return true
}
