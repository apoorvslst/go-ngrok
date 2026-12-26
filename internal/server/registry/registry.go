package registry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

// TunnelState represents the lifecycle status of a registered tunnel.
type TunnelState string

const (
	StateActive      TunnelState = "ACTIVE"
	StateGracePeriod TunnelState = "GRACE_PERIOD"
)

// Tunnel represents an active or held reverse tunnel connection.
type Tunnel struct {
	Subdomain   string
	Session     *yamux.Session
	ClientAddr  string
	Token       string      // Secret auth token to verify ownership on reconnect
	State       TunnelState // ACTIVE or GRACE_PERIOD
	CreatedAt   time.Time
	GraceExpiry time.Time // The timestamp when the reservation expires
	BasicAuth   string    // Optional "username:password" required from public visitors
}

// Registry holds all registered tunnels safely across multiple goroutines.
type Registry struct {
	mu       sync.RWMutex
	tunnels  map[string]*Tunnel
	onExpire func(subdomain string) // Optional hook invoked when StartCleaner evicts an expired tunnel
}

// SetOnExpire registers a callback fired whenever StartCleaner permanently removes
// an expired tunnel (used to evict per-subdomain rate-limiter buckets & semaphores).
func (r *Registry) SetOnExpire(fn func(subdomain string)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onExpire = fn
}

// NewRegistry creates a new, empty in-memory registry.
func NewRegistry() *Registry {
	return &Registry{
		tunnels: make(map[string]*Tunnel),
	}
}

// Register adds a tunnel to the registry or checks grace period ownership. Returns error if subdomain already taken.
func (r *Registry) Register(subdomain string, session *yamux.Session, addr string, token string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if subdomain is already taken
	if existing, ok := r.tunnels[subdomain]; ok {
		// If currently active, reject
		if existing.State == StateActive {
			return fmt.Errorf("subdomain '%s' already registered by client %s", subdomain, existing.ClientAddr)
		}
		// If in grace period by another client, reject
		if existing.Token != token {
			return fmt.Errorf("subdomain '%s' is currently reserved in grace period by another client", subdomain)
		}
		// If in grace period and tokens match, reclaim!
		existing.State = StateActive
		existing.Session = session
		existing.ClientAddr = addr
		existing.GraceExpiry = time.Time{}
		slog.Info("tunnel successfully reclaimed from grace period via Register",
			"subdomain", subdomain,
			"client_addr", addr,
		)
		return nil
	}

	r.tunnels[subdomain] = &Tunnel{
		Subdomain:  subdomain,
		Session:    session,
		ClientAddr: addr,
		Token:      token,
		State:      StateActive,
		CreatedAt:  time.Now(),
	}

	slog.Info("tunnel registered",
		"subdomain", subdomain,
		"client_addr", addr,
	)
	return nil
}

// SetBasicAuth stores optional "username:password" visitor credentials on a registered tunnel.
func (r *Registry) SetBasicAuth(subdomain, creds string) {
	r.mu.Lock() // Exclusive write lock because we're modifying a shared map entry
	defer r.mu.Unlock()

	if tunnel, ok := r.tunnels[subdomain]; ok {
		tunnel.BasicAuth = creds
	}
}

// Get finds an active tunnel by its subdomain. If tunnel is in grace period or doesn't exist, returns false.
func (r *Registry) Get(subdomain string) (*Tunnel, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tunnel, ok := r.tunnels[subdomain]
	if !ok || tunnel.State != StateActive {
		return nil, false
	}
	return tunnel, true
}

// MarkGracePeriod marks a tunnel as disconnected but holds the subdomain reservation.
func (r *Registry) MarkGracePeriod(subdomain string, graceDuration time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	tunnel, ok := r.tunnels[subdomain]
	if !ok {
		return
	}

	tunnel.State = StateGracePeriod
	tunnel.GraceExpiry = time.Now().Add(graceDuration)
	tunnel.Session = nil // Clear the dead TCP/Yamux session

	slog.Info("tunnel entered grace period",
		"subdomain", subdomain,
		"hold_duration", graceDuration.String(),
	)
}

// Reattach reclaims a tunnel in grace period if the token matches.
func (r *Registry) Reattach(subdomain string, token string, newSession *yamux.Session, addr string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	tunnel, ok := r.tunnels[subdomain]
	if !ok {
		return errors.New("tunnel not found in registry")
	}

	if tunnel.State != StateGracePeriod {
		return fmt.Errorf("subdomain '%s' is not in grace period (state: %s)", subdomain, tunnel.State)
	}

	if time.Now().After(tunnel.GraceExpiry) {
		delete(r.tunnels, subdomain)
		return errors.New("grace period has expired")
	}

	if tunnel.Token != token {
		return errors.New("unauthorized: token does not match original tunnel owner")
	}

	// Reattach successfully
	tunnel.State = StateActive
	tunnel.Session = newSession
	tunnel.ClientAddr = addr
	tunnel.GraceExpiry = time.Time{}

	slog.Info("tunnel successfully reattached from grace period!",
		"subdomain", subdomain,
		"client_addr", addr,
	)
	return nil
}

// Delete removes a tunnel from the registry permanently.
func (r *Registry) Delete(subdomain string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.tunnels[subdomain]; ok {
		delete(r.tunnels, subdomain)
		slog.Info("tunnel deregistered permanently", "subdomain", subdomain)
	}
}

// StartCleaner periodically removes expired tunnels from grace period.
func (r *Registry) StartCleaner(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var expired []string
			r.mu.Lock()
			now := time.Now()
			for sub, tunnel := range r.tunnels {
				if tunnel.State == StateGracePeriod && now.After(tunnel.GraceExpiry) {
					delete(r.tunnels, sub)
					expired = append(expired, sub)
					slog.Info("grace period expired, subdomain permanently released", "subdomain", sub)
				}
			}
			cb := r.onExpire
			r.mu.Unlock()

			// Fire eviction callbacks outside the registry lock to prevent AB-BA deadlocks.
			if cb != nil {
				for _, sub := range expired {
					cb(sub)
				}
			}
		}
	}
}

// ActiveCount returns how many tunnels are currently active (not in grace period).
func (r *Registry) ActiveCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	count := 0
	for _, t := range r.tunnels {
		if t.State == StateActive {
			count++
		}
	}
	return count
}

// TunnelInfo is a safe snapshot of a registered tunnel for admin dashboards.
// It intentionally omits the raw tunnel Token and BasicAuth password.
type TunnelInfo struct {
	Subdomain        string      `json:"subdomain"`
	State            TunnelState `json:"state"`
	ClientAddr       string      `json:"client_addr"`
	CreatedAt        time.Time   `json:"created_at"`
	GraceExpiry      *time.Time  `json:"grace_expiry,omitempty"`
	BasicAuthEnabled bool        `json:"basic_auth_enabled"`
}

// List returns snapshots of all ACTIVE and GRACE_PERIOD tunnels sorted by subdomain.
func (r *Registry) List() []TunnelInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]TunnelInfo, 0, len(r.tunnels))
	for _, t := range r.tunnels {
		var expiry *time.Time
		if !t.GraceExpiry.IsZero() {
			ts := t.GraceExpiry
			expiry = &ts
		}
		out = append(out, TunnelInfo{
			Subdomain:        t.Subdomain,
			State:            t.State,
			ClientAddr:       t.ClientAddr,
			CreatedAt:        t.CreatedAt,
			GraceExpiry:      expiry,
			BasicAuthEnabled: t.BasicAuth != "",
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Subdomain < out[j].Subdomain
	})
	return out
}

/*
================================================================================
 REAL-WORLD EXAMPLE: The Café Table Reservation (Grace Period)
================================================================================

1. Register("apoorv", session, addr, "secret123"):
   - You sit down at table "apoorv", show your ID ("secret123").
   - State becomes ACTIVE.

2. MarkGracePeriod("apoorv", 45*time.Second):
   - You step away to wash your hands (Wi-Fi drop).
   - The waiter puts a "RESERVED - 45s" sign on your table.
   - Session is cleared (nil), but the table is locked for you!
   - If a stranger comes and asks for table "apoorv", the waiter says:
     "Sorry, reserved in grace period!"

3. Reattach("apoorv", "secret123", newSession, addr):
   - You return, show your ID ("secret123").
   - Waiter removes the sign, re-attaches you, State is ACTIVE again!

4. StartCleaner(ctx, 5*time.Second):
   - Every 5 seconds, the janitor checks all tables.
   - If a table has been empty longer than 45 seconds, the janitor clears it
     so someone else can use it.
================================================================================
*/
