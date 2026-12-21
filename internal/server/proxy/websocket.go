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

	// Real-world example: Vite HMR, live chat, or drone GPS telemetry starts as a
	// normal HTTP request with "Connection: Upgrade" and "Upgrade: websocket".
	// After Hijack(), http.Server stops managing this socket (and cancels
	// r.Context() when ServeHTTP returns), so this goroutine owns both sockets
	// and must call releaseFn() when either side disconnects.
	go func() {
		defer clientConn.Close()
		defer stream.Close()
		if releaseFn != nil {
			defer releaseFn()
		}

		// Replay the original HTTP Upgrade request (including Sec-WebSocket-Key)
		// onto the Yamux stream so the local app completes the 101 handshake.
		if err := r.Write(stream); err != nil {
			slog.Error("failed to write websocket upgrade request to stream", "subdomain", subdomain, "request_id", reqID, "err", err)
			return
		}

		// If the visitor sent bytes right behind the HTTP headers, Go's HTTP parser
		// may already have read them into brw. Forward those buffered bytes first so
		// the opening WebSocket frame is not silently lost.
		if brw != nil && brw.Reader.Buffered() > 0 {
			buffered := make([]byte, brw.Reader.Buffered())
			if n, readErr := brw.Read(buffered); readErr == nil && n > 0 {
				_, _ = stream.Write(buffered[:n])
			}
		}

		// Copy raw bytes in both directions until either side hangs up.
		// Buffered channel (cap 2) lets the second io.Copy exit cleanly without
		// blocking forever on a channel send after we return.
		errChan := make(chan error, 2)
		go func() {
			_, e := io.Copy(stream, clientConn)
			errChan <- e
		}()
		go func() {
			_, e := io.Copy(clientConn, stream)
			errChan <- e
		}()

		// Wait for the first direction to finish/error; deferred Closes tear down
		// the other half immediately so this goroutine doesn't linger.
		<-errChan
	}()

	return true
}

/*
Real-world picture (WebSockets vs normal HTTP):

Normal HTTP is like sending postcards: one request goes in, one reply comes back,
and the exchange is done. Features like Vite hot-reload, live chat, or drone GPS
telemetry need an open phone call instead, where both sides can talk anytime.

When a browser asks for that upgrade ("Connection: Upgrade", "Upgrade: websocket"):
  1. We open a dedicated Yamux stream to the developer's laptop.
  2. We call Hijack() so Go's HTTP server steps aside and hands us the raw socket.
  3. We forward the original HTTP Upgrade request (plus any bytes already buffered
     in brw) so the laptop's app can reply "101 Switching Protocols".
  4. Two io.Copy goroutines relay bytes in both directions until either side hangs up,
     then deferred closes clean up both sockets and free the semaphore slot.
*/
