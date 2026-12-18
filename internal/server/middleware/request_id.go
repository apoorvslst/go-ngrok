package middleware // Belongs to the HTTP middleware package

import (
	"context"      // Used to store and pass the request ID safely across function calls
	"crypto/rand"  // Cryptographically secure random byte generator
	"encoding/hex" // Converts raw random bytes into readable hex strings (e.g. "a3f91c08b210")
	"net/http"     // Standard Go HTTP server, request, and response types
)

// RequestIDHeader is the HTTP header name used to carry the trace ID.
const RequestIDHeader = "X-Request-Id"

// ctxKeyRequestID is an unexported empty struct used as the context key
// so no external package can accidentally overwrite our value.
type ctxKeyRequestID struct{}

// generateRequestID creates a 12-character random hex string (6 random bytes).
func generateRequestID() string {
	b := make([]byte, 6)         // Allocate a slice of 6 bytes (6 bytes = 12 hex characters)
	_, _ = rand.Read(b)          // Fill the slice with random bytes from the OS
	return hex.EncodeToString(b) // Encode bytes to a lowercase hex string and return it
}

// RequestID is middleware that ensures every request has a unique trace ID.
func RequestID(next http.Handler) http.Handler {
	// Return an http.HandlerFunc that wraps the downstream handler ("next").
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader) // Check if the caller already sent an X-Request-Id header
		if id == "" {                       // If no ID was provided...
			id = generateRequestID() // ...generate a brand new unique ID
		}

		ctx := context.WithValue(r.Context(), ctxKeyRequestID{}, id) // Attach the ID to the request's context
		w.Header().Set(RequestIDHeader, id)                          // Send the ID back to the visitor in the response header
		r.Header.Set(RequestIDHeader, id)                            // Forward the ID down the tunnel to the client & local app

		next.ServeHTTP(w, r.WithContext(ctx)) // Call the next handler using the updated request + context
	})
}

// GetRequestID safely reads the trace ID out of a context (returns "" if missing).
func GetRequestID(ctx context.Context) string {
	if ctx == nil { // Guard against a nil context so we never panic
		return ""
	}
	if id, ok := ctx.Value(ctxKeyRequestID{}).(string); ok { // Safely assert that the stored value is a string
		return id // Return the extracted ID
	}
	return "" // Return empty string if no ID was stored in ctx
}
