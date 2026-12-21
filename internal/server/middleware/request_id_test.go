package middleware // Same package so we can test middleware directly

import (
	"net/http"          // Standard HTTP types and status codes
	"net/http/httptest" // Fake HTTP requests & response recorders for unit tests
	"testing"           // Go's built-in testing framework
)

// TestRequestID_GeneratesNew verifies a fresh ID is created when none is sent.
func TestRequestID_GeneratesNew(t *testing.T) {
	var ctxID, reqHeaderID string // Variables to capture what the inner handler sees

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // Dummy inner handler
		ctxID = GetRequestID(r.Context())           // Read the ID from context
		reqHeaderID = r.Header.Get(RequestIDHeader) // Read the ID from the forwarded request header
		w.WriteHeader(http.StatusOK)                // Reply with 200 OK
	})

	req := httptest.NewRequest(http.MethodGet, "/hello", nil) // Fake GET request with no X-Request-Id header
	rr := httptest.NewRecorder()                              // Fake ResponseWriter that records headers & status

	RequestID(inner).ServeHTTP(rr, req) // Wrap inner handler with RequestID and execute

	if ctxID == "" { // Fail if no ID was generated
		t.Fatal("expected generated request ID in context, got empty string")
	}
	if reqHeaderID != ctxID { // Fail if forwarded request header doesn't match context ID
		t.Fatalf("forwarded request header %q != context ID %q", reqHeaderID, ctxID)
	}
	if respID := rr.Header().Get(RequestIDHeader); respID != ctxID { // Fail if response header doesn't match context ID
		t.Fatalf("response header %q != context ID %q", respID, ctxID)
	}
}

// TestRequestID_PreservesExisting verifies an existing X-Request-Id is reused, not overwritten.
func TestRequestID_PreservesExisting(t *testing.T) {
	var ctxID string // Variable to capture the ID inside the handler

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // Dummy inner handler
		ctxID = GetRequestID(r.Context()) // Read the ID from context
		w.WriteHeader(http.StatusOK)      // Reply with 200 OK
	})

	req := httptest.NewRequest(http.MethodGet, "/hello", nil) // Fake GET request
	req.Header.Set(RequestIDHeader, "trace-123")              // Pre-populate an existing trace ID
	rr := httptest.NewRecorder()                              // Fake ResponseWriter

	RequestID(inner).ServeHTTP(rr, req) // Run middleware

	if ctxID != "trace-123" { // Ensure context kept "trace-123"
		t.Fatalf("expected context ID %q, got %q", "trace-123", ctxID)
	}
	if respID := rr.Header().Get(RequestIDHeader); respID != "trace-123" { // Ensure response header kept "trace-123"
		t.Fatalf("expected response header %q, got %q", "trace-123", respID)
	}
}
