package telemetry

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

/*
	🧠 Concept: Live Terminal Dashboard (Ngrok Style)
	Developer jab `go run ./cmd/client` run karta hai, toh terminal par ek clean,
	informative dashboard display hona chahiye:
	- Public Tunnel URL: https://gaurav.tunnel.dev
	- Local Web App Forwarding: http://localhost:3000
	- Inspector Web Interface: http://localhost:4040
	- Real-time stats: Total requests, Active streams, Latency, Data transferred.

	Sabhi metrics thread-safe atomic counters (`sync/atomic`) se track hote hain,
	taaki multiple concurrent streams ke dauraan bhi koi data race na ho!
*/
const (   
	StatusOnline       = "ONLINE"
	StatusReconnecting = "RECONNECTING"
	StatusOffline      = "OFFLINE"
)
// ClientStats tracks real-time metrics on the developer's machine using atomic operations.
type ClientStats struct {
	TotalRequests int64
	ActiveStreams int64
	TotalBytesIn  int64
	TotalBytesOut int64
	LastLatencyMs int64
}

// TerminalDashboard manages the terminal UI and live telemetry reporting.
type TerminalDashboard struct {
	Subdomain string
	TargetURL string
	ServerURL string
	Stats     *ClientStats
	mu 		sync.RWMutex
	status  string
}

// NewTerminalDashboard creates a new terminal telemetry manager.
func NewTerminalDashboard(subdomain, targetURL, serverURL string) *TerminalDashboard {
	return &TerminalDashboard{
		Subdomain: subdomain,
		TargetURL: targetURL,
		ServerURL: serverURL,
		Stats:     &ClientStats{},
		status:  StatusOnline,
	}
}

// SetStatus safely updates tunnel connection status (ONLINE / RECONNECTING / OFFLINE).
func (td *TerminalDashboard) SetStatus(status string) {
	td.mu.Lock()
	defer td.mu.Unlock()
	td.status = status
}
// GetStatus safely reads current tunnel status.
func (td *TerminalDashboard) GetStatus() string {
	td.mu.RLock()
	defer td.mu.RUnlock()
	return td.status
}
// FormatBytes converts raw byte counts into readable B, KB, or MB strings.
func FormatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	if b < unit*unit {
		return fmt.Sprintf("%.1f KB", float64(b)/float64(unit))
	}
	return fmt.Sprintf("%.2f MB", float64(b)/float64(unit*unit))
}

// RecordRequest updates request metrics atomically after a request finishes.
func (td *TerminalDashboard) RecordRequest(latencyMs int64, bytesIn, bytesOut int64) {
	atomic.AddInt64(&td.Stats.TotalRequests, 1)
	atomic.AddInt64(&td.Stats.TotalBytesIn, bytesIn)
	atomic.AddInt64(&td.Stats.TotalBytesOut, bytesOut)
	atomic.StoreInt64(&td.Stats.LastLatencyMs, latencyMs)
}

// IncActiveStreams increments active stream count.
func (td *TerminalDashboard) IncActiveStreams() {
	atomic.AddInt64(&td.Stats.ActiveStreams, 1)
}

// DecActiveStreams decrements active stream count.
func (td *TerminalDashboard) DecActiveStreams() {
	atomic.AddInt64(&td.Stats.ActiveStreams, -1)
}

// RenderBanner outputs the clean Ngrok-style status banner to terminal.
func (td *TerminalDashboard) RenderBanner() {
	in := atomic.LoadInt64(&td.Stats.TotalBytesIn)
	out := atomic.LoadInt64(&td.Stats.TotalBytesOut)

	fmt.Printf("\n===\n")
	fmt.Printf("  Status:              %s\n", td.GetStatus())
	fmt.Printf("  Go-Ngrok Tunnel:     https://%s.tunnel.dev\n", td.Subdomain)
	fmt.Printf("  Forwarding to:       %s\n", td.TargetURL)
	fmt.Printf("  Inspector Web:       http://localhost:4040\n")
	fmt.Printf("  Server Gateway:      %s\n", td.ServerURL)
	fmt.Printf("===\n")
	fmt.Printf("  Live Telemetry:\n")
	fmt.Printf("  Total Requests:      %d\n", atomic.LoadInt64(&td.Stats.TotalRequests))
	fmt.Printf("  Active Streams:      %d\n", atomic.LoadInt64(&td.Stats.ActiveStreams))
	fmt.Printf("  Last Latency:        %dms\n", atomic.LoadInt64(&td.Stats.LastLatencyMs))
	fmt.Printf("  Traffic (In / Out):  %s / %s\n", FormatBytes(in), FormatBytes(out))
	fmt.Printf("===\n\n")
}

// StartLiveLoop prints live telemetry updates whenever traffic or status changes until ctx cancels.
func (td *TerminalDashboard) StartLiveLoop(ctx context.Context, refreshInterval time.Duration) {
	if refreshInterval <= 0 {
		refreshInterval = 2 * time.Second
	}
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()

	lastReqs := atomic.LoadInt64(&td.Stats.TotalRequests)
	lastStatus := td.GetStatus()

	for {
		select {
		case <-ctx.Done():  // ctrl c dabao and dashboard goroutines exit instantly
			return
		case <-ticker.C:
			reqs := atomic.LoadInt64(&td.Stats.TotalRequests)
			active := atomic.LoadInt64(&td.Stats.ActiveStreams)
			latency := atomic.LoadInt64(&td.Stats.LastLatencyMs)
			in := atomic.LoadInt64(&td.Stats.TotalBytesIn)
			out := atomic.LoadInt64(&td.Stats.TotalBytesOut)
			status := td.GetStatus()

			if reqs != lastReqs || status != lastStatus || active > 0 {
				fmt.Printf("[LIVE %s] reqs=%d active=%d latency=%dms traffic=%s/%s\n",
					status, reqs, active, latency, FormatBytes(in), FormatBytes(out))
				lastReqs = reqs
				lastStatus = status
			}
		}
	}
}