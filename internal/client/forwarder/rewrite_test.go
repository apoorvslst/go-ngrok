package forwarder

import (
	"net/http/httptest"
	"testing"
)

func TestRewriteRequestHost(t *testing.T) {
	req := httptest.NewRequest("GET", "http://demo.tunnel.dev:8080/api/test", nil)
	req.Host = "demo.tunnel.dev:8080"

	RewriteRequestHost(req, "localhost:5173")

	if req.Host != "localhost:5173" {
		t.Errorf("expected req.Host to be localhost:5173, got %q", req.Host)
	}
	if req.Header.Get("Host") != "localhost:5173" {
		t.Errorf("expected Host header to be localhost:5173, got %q", req.Header.Get("Host"))
	}
	if req.Header.Get("X-Forwarded-Host") != "demo.tunnel.dev:8080" {
		t.Errorf("expected X-Forwarded-Host to be demo.tunnel.dev:8080, got %q", req.Header.Get("X-Forwarded-Host"))
	}
}