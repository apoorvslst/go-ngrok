package inspector

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// TestCaptureRequest_RestoresBody verifies that CaptureRequest reads up to cap and restores stream.
func TestCaptureRequest_RestoresBody(t *testing.T) {
	originalContent := "hello world from webhook test payload"
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/webhook", strings.NewReader(originalContent))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Custom-Header", "test-value")

	// Capture karo with 1MB limit
	record, err := CaptureRequest(req, 1024*1024)
	if err != nil {
		t.Fatalf("CaptureRequest failed: %v", err)
	}

	if record.Method != http.MethodPost {
		t.Errorf("expected POST method, got %s", record.Method)
	}
	if record.Path != "/webhook" {
		t.Errorf("expected /webhook path, got %s", record.Path)
	}
	if record.Headers["X-Custom-Header"] != "test-value" {
		t.Errorf("missing header in record: %v", record.Headers)
	}
	if record.RequestBody != originalContent {
		t.Errorf("body mismatch: got %q, want %q", record.RequestBody, originalContent)
	}
	if record.IsTruncated {
		t.Errorf("expected not truncated, got truncated")
	}

	// 🔥 Sabse zaroori: downstream reader ke liye body intact honi chahiye!
	restoredBytes, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("failed to read restored req.Body: %v", err)
	}
	if string(restoredBytes) != originalContent {
		t.Fatalf("restored body mismatch! Downstream would get corrupted data: got %q, want %q",
			string(restoredBytes), originalContent)
	}
}

// TestCaptureRequest_CappedTruncation tests that bodies larger than cap are marked truncated.
func TestCaptureRequest_CappedTruncation(t *testing.T) {
	largeContent := strings.Repeat("A", 100) // 100 bytes
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/upload", strings.NewReader(largeContent))

	// Cap at 10 bytes
	record, err := CaptureRequest(req, 10)
	if err != nil {
		t.Fatalf("CaptureRequest failed: %v", err)
	}

	if !record.IsTruncated {
		t.Fatalf("expected record to be marked truncated")
	}
	if len(record.RequestBody) != 10 {
		t.Fatalf("expected captured body length 10, got %d", len(record.RequestBody))
	}

	// Downstream read should still read ALL 100 bytes!
	allBytes, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("failed to read downstream body: %v", err)
	}
	if len(allBytes) != 100 {
		t.Fatalf("downstream body should receive all 100 bytes, got %d", len(allBytes))
	}
}

// TestReplayRequest verifies that ReplayRequest sends an identical request to the target server.
func TestReplayRequest(t *testing.T) {
	receivedMethod := ""
	receivedPath := ""
	receivedBody := ""
	receivedReplayedHeader := ""

	// Local dummy backend
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		receivedPath = r.URL.Path
		receivedReplayedHeader = r.Header.Get("X-GoNgrok-Replayed")
		bodyBytes, _ := io.ReadAll(r.Body)
		receivedBody = string(bodyBytes)

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"status":"created"}`))
	}))
	defer backend.Close()

	record := &RequestRecord{
		ID:          "rec-123",
		Method:      http.MethodPost,
		Path:        "/api/checkout",
		Headers:     map[string]string{"Content-Type": "application/json"},
		RequestBody: `{"order_id":"999"}`,
	}

	resp, duration, err := ReplayRequest(record, backend.URL)
	if err != nil {
		t.Fatalf("ReplayRequest failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("expected 201 Created, got %d", resp.StatusCode)
	}
	if duration < 0 {
		t.Errorf("duration should be positive, got %d", duration)
	}
	if receivedMethod != http.MethodPost {
		t.Errorf("expected POST, got %s", receivedMethod)
	}
	if receivedPath != "/api/checkout" {
		t.Errorf("expected /api/checkout, got %s", receivedPath)
	}
	if receivedBody != `{"order_id":"999"}` {
		t.Errorf("body mismatch: got %s", receivedBody)
	}
	if receivedReplayedHeader != "true" {
		t.Errorf("expected X-GoNgrok-Replayed: true header")
	}
}

// TestInspectorServer_Endpoints verifies /api/requests and /api/replay HTTP APIs.
func TestInspectorServer_Endpoints(t *testing.T) {
	// 1. Setup local backend
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok from backend"))
	}))
	defer backend.Close()

	storage := NewRingBuffer(10)
	server := NewServer(":0", storage, backend.URL)
	handler := server.Handler()

	// 2. Initially empty requests API
	req := httptest.NewRequest(http.MethodGet, "/api/requests", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var emptyList []*RequestRecord
	if err := json.Unmarshal(rr.Body.Bytes(), &emptyList); err != nil {
		t.Fatalf("failed to decode empty list: %v", err)
	}
	if len(emptyList) != 0 {
		t.Fatalf("expected 0 records, got %d", len(emptyList))
	}

	// 3. Add a record and test /api/requests
	rec := &RequestRecord{
		ID:          "test-id-1",
		Method:      "GET",
		Path:        "/ping",
		Headers:     map[string]string{"Accept": "text/plain"},
		RequestBody: "",
	}
	storage.Add(rec)

	req = httptest.NewRequest(http.MethodGet, "/api/requests", nil)
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	var list []*RequestRecord
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatalf("failed to decode list: %v", err)
	}
	if len(list) != 1 || list[0].ID != "test-id-1" {
		t.Fatalf("expected record test-id-1, got %v", list)
	}

	// 4. Test /api/replay
	req = httptest.NewRequest(http.MethodPost, "/api/replay?id=test-id-1", nil)
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on replay, got %d: %s", rr.Code, rr.Body.String())
	}

	// 5. Test GET / (HTML dashboard)
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on dashboard, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "GoNgrok Traffic Inspector") {
		t.Fatalf("dashboard missing title keyword")
	}
}

func TestInspectorServer_DualMode_SelfHostedProvisionAndModeToggle(t *testing.T) {
	storage := NewRingBuffer(10)
	srv := NewServer(":0", storage, "http://localhost:3000")
	srv.SetConfigPath(filepath.Join(t.TempDir(), ".tunnel.yaml"))
	h := srv.Handler()

	// 1. Default mode must be self_hosted
	req := httptest.NewRequest(http.MethodGet, "/api/mode", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"self_hosted"`) {
		t.Fatalf("expected default mode self_hosted, got %d: %s", rr.Code, rr.Body.String())
	}

	// 2. Flow 2: Self-hosted demo provision returns tun_live_... token and persists to config
	provBody := bytes.NewBufferString(`{"provider":"demo","cloud_api_key":"demo_cloud_key_999"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/self-hosted/provision", provBody)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated || !strings.Contains(rr.Body.String(), `"tun_live_`) {
		t.Fatalf("expected 201 with tun_live_ token, got %d: %s", rr.Code, rr.Body.String())
	}

	// 3. Toggle to managed mode
	toggleBody := bytes.NewBufferString(`{"mode":"managed"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/mode", toggleBody)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"managed"`) {
		t.Fatalf("expected mode managed after toggle, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestInspectorServer_RelayWebhook(t *testing.T) {
	var gotPath, gotEvent, gotBody string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotEvent = r.Header.Get("X-Webhook-Source")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"received":true}`))
	}))
	defer backend.Close()

	storage := NewRingBuffer(10)
	srv := NewServer(":0", storage, backend.URL)
	h := srv.Handler()

	payload := `{"method":"POST","path":"/webhooks/stripe","headers":{"Content-Type":"application/json","X-Webhook-Source":"stripe-test"},"body":"{\"id\":\"evt_123\"}"}`
	req := httptest.NewRequest(http.MethodPost, "/api/relay-webhook", strings.NewReader(payload))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var out struct {
		Status       string `json:"status"`
		StatusCode   int    `json:"status_code"`
		ResponseBody string `json:"response_body"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode relay response: %v", err)
	}
	if out.Status != "ok" || out.StatusCode != http.StatusAccepted {
		t.Fatalf("unexpected relay output: %+v", out)
	}
	if out.ResponseBody != `{"received":true}` {
		t.Fatalf("unexpected response body: %q", out.ResponseBody)
	}
	if gotPath != "/webhooks/stripe" || gotEvent != "stripe-test" || gotBody != `{"id":"evt_123"}` {
		t.Fatalf("backend mismatch: path=%q header=%q body=%q", gotPath, gotEvent, gotBody)
	}

	records := storage.GetAll()
	if len(records) != 1 || records[0].StatusCode != http.StatusAccepted || records[0].ResponseBody != `{"received":true}` {
		t.Fatalf("expected captured record in RingBuffer, got %+v", records)
	}
}
