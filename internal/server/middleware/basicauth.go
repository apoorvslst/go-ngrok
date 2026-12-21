package middleware

import (
	"crypto/subtle" // Provides ConstantTimeCompare to stop timing side-channel attacks
	"net/http"      // Standard HTTP request/response types & r.BasicAuth() parser
)

/*
================================================================================
 REAL-WORLD EXAMPLE: The VIP Door Bouncer (HTTP Basic Auth)
================================================================================

When a developer shares an unfinished dashboard (`--basic-auth "demo:secret123"`):
1. A visitor opens https://apoorv.tunnel.dev without a password.
2. CheckBasicAuth sees no valid "Authorization: Basic ..." header.
3. Server responds with:
   - Status: 401 Unauthorized
   - Header: WWW-Authenticate: Basic realm="Restricted Tunnel Access"
4. Seeing that header, Chrome/Safari/Edge automatically pops up a native
   Username + Password dialog!
5. When the user submits matching credentials, ConstantTimeCompare verifies them
   safely and lets the request pass through to the tunnel.
================================================================================
*/

// CheckBasicAuth validates HTTP Basic Auth credentials against expectedCreds ("user:pass").
// Returns true if authorized (or if expectedCreds is empty).
// On failure, it writes 401 Unauthorized + WWW-Authenticate and returns false.
func CheckBasicAuth(expectedCreds string, w http.ResponseWriter, r *http.Request) bool {
	// If the tunnel owner didn't configure BasicAuth, let every visitor through.
	if expectedCreds == "" {
		return true
	}

	// r.BasicAuth() automatically decodes the Base64 "Authorization: Basic <...>" header.
	user, pass, ok := r.BasicAuth()
	provided := user + ":" + pass

	// ConstantTimeCompare compares every byte in the exact same CPU time, even on a
	// wrong first character, preventing attackers from guessing passwords via timing.
	if !ok || subtle.ConstantTimeCompare([]byte(provided), []byte(expectedCreds)) != 1 {
		// WWW-Authenticate tells web browsers to pop up a native login prompt.
		w.Header().Set("WWW-Authenticate", `Basic realm="Restricted Tunnel Access"`)
		http.Error(w, "401 Unauthorized: Valid credentials required", http.StatusUnauthorized)
		return false
	}

	return true
}

// BasicAuthMiddleware wraps an http.Handler so only visitors with matching
// "username:password" credentials can reach it.
func BasicAuthMiddleware(expectedCreds string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !CheckBasicAuth(expectedCreds, w, r) {
			return
		}
		next.ServeHTTP(w, r)
	})
}
