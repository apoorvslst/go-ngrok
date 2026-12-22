package config

import (
	"flag"     // Standard Go CLI flag parser (-control, -domain, etc.)
	"fmt"      // Formatted startup banner output
	"net/url"  // Safely parses Postgres DSNs so we can mask only the password
	"os"       // Reads environment variables (os.Getenv)
	"strconv"  // Converts env string values ("1000", "500") into int/float64
	"time"     // Parses duration strings like "45s"
)

// ServerConfig holds all runtime configuration for cmd/server.
// Precedence: CLI Flag > Environment Variable > Default Value.
type ServerConfig struct {
	ControlAddr string
	PublicAddr  string
	AdminAddr   string
	DomainRoot  string
	PostgresDSN string
	StaticToken string
	AdminToken  string
	TLSCert     string
	TLSKey      string
	MaxStreams  int
	RateLimit   float64
	RateBurst   float64
	GracePeriod time.Duration
}

// LoadServerConfig parses CLI flags and falls back to environment variables
// when a flag was left at its default value.
func LoadServerConfig() ServerConfig {
	const (
		defControl    = ":9000"
		defPublic     = ":8080"
		defAdmin      = ":9090"
		defDomain     = "tunnel.dev"
		defDSN        = ""
		defToken      = "dev-secret-token"
		defAdminTok   = "dev-admin-token"
		defTLSCert    = ""
		defTLSKey     = ""
		defMaxStreams = 1000
		defRateLimit  = 500.0
		defRateBurst  = 1000.0
		defGrace      = 45 * time.Second
	)

	var cfg ServerConfig
	flag.StringVar(&cfg.ControlAddr, "control", defControl, "Control listener bind address (clients connect here)")
	flag.StringVar(&cfg.PublicAddr, "public", defPublic, "Public HTTP listener bind address (visitors arrive here)")
	flag.StringVar(&cfg.AdminAddr, "admin", defAdmin, "Private admin/metrics/pprof bind address")
	flag.StringVar(&cfg.DomainRoot, "domain", defDomain, "Root domain for subdomain routing")
	flag.StringVar(&cfg.PostgresDSN, "dsn", defDSN, "PostgreSQL DSN (empty = in-memory dev store)")
	flag.StringVar(&cfg.StaticToken, "token", defToken, "Fallback dev token when using in-memory store")
	flag.StringVar(&cfg.AdminToken, "admin-token", defAdminTok, "Bearer token protecting /debug/pprof/")
	flag.StringVar(&cfg.TLSCert, "tls-cert", defTLSCert, "Path to TLS certificate file for control listener (:9000)")
	flag.StringVar(&cfg.TLSKey, "tls-key", defTLSKey, "Path to TLS private key file for control listener (:9000)")
	flag.IntVar(&cfg.MaxStreams, "max-streams", defMaxStreams, "Max concurrent streams per tunnel")
	flag.Float64Var(&cfg.RateLimit, "rate-limit", defRateLimit, "Per-subdomain token bucket refill rate (req/sec)")
	flag.Float64Var(&cfg.RateBurst, "rate-burst", defRateBurst, "Per-subdomain token bucket burst capacity")
	flag.DurationVar(&cfg.GracePeriod, "grace", defGrace, "Subdomain reservation hold duration on disconnect")
	flag.Parse()

	cfg.ControlAddr = envStr("TUNNEL_CONTROL_ADDR", cfg.ControlAddr, defControl)
	cfg.PublicAddr = envStr("TUNNEL_PUBLIC_ADDR", cfg.PublicAddr, defPublic)
	cfg.AdminAddr = envStr("TUNNEL_ADMIN_ADDR", cfg.AdminAddr, defAdmin)
	cfg.DomainRoot = envStr("TUNNEL_DOMAIN", cfg.DomainRoot, defDomain)
	cfg.PostgresDSN = envStr("TUNNEL_POSTGRES_DSN", cfg.PostgresDSN, defDSN)
	cfg.StaticToken = envStr("TUNNEL_STATIC_TOKEN", cfg.StaticToken, defToken)
	cfg.AdminToken = envStr("TUNNEL_ADMIN_TOKEN", cfg.AdminToken, defAdminTok)
	cfg.TLSCert = envStr("TUNNEL_TLS_CERT", cfg.TLSCert, defTLSCert)
	cfg.TLSKey = envStr("TUNNEL_TLS_KEY", cfg.TLSKey, defTLSKey)
	cfg.MaxStreams = envInt("TUNNEL_MAX_STREAMS", cfg.MaxStreams, defMaxStreams)
	cfg.RateLimit = envFloat("TUNNEL_RATE_LIMIT", cfg.RateLimit, defRateLimit)
	cfg.RateBurst = envFloat("TUNNEL_RATE_BURST", cfg.RateBurst, defRateBurst)
	cfg.GracePeriod = envDuration("TUNNEL_GRACE_PERIOD", cfg.GracePeriod, defGrace)

	return cfg
}

// MaskSecret hides sensitive tokens in logs/banners (e.g. "dev-admin-token" -> "dev-***ken").
func MaskSecret(s string) string {
	if s == "" {
		return "(unset)"
	}
	if len(s) <= 8 {
		return "***"
	}
	return s[:4] + "***" + s[len(s)-3:]
}

// MaskDSN replaces only the password inside a Postgres URL with "***" so startup
// logs remain safe to share or paste into bug reports. url.Parse handles special
// characters and query strings more reliably than naive string splitting.
func MaskDSN(dsn string) string {
	if dsn == "" {
		return "(in-memory dev store)"
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return "***"
	}
	if u.User != nil {
		if _, hasPass := u.User.Password(); hasPass {
			u.User = url.UserPassword(u.User.Username(), "***")
		}
	}
	return u.String()
}

// PrintBanner prints the server startup summary with all secrets masked.
func (c ServerConfig) PrintBanner() {
	fmt.Println("============================================================")
	fmt.Println("🚀 Go-Ngrok Tunnel Server")
	fmt.Println("============================================================")
	fmt.Printf("Control Listener:    %s\n", c.ControlAddr)
	fmt.Printf("Public  Listener:    %s\n", c.PublicAddr)
	fmt.Printf("Admin   Listener:    %s (/metrics, /healthz, /debug/pprof/)\n", c.AdminAddr)
	fmt.Printf("Domain Root:         %s\n", c.DomainRoot)
	fmt.Printf("Max Streams/Tunnel:  %d\n", c.MaxStreams)
	fmt.Printf("Rate Limit / Burst:  %.0f req/s (burst %.0f)\n", c.RateLimit, c.RateBurst)
	fmt.Printf("Grace Period:        %s\n", c.GracePeriod)
	fmt.Printf("Auth Store:          %s\n", MaskDSN(c.PostgresDSN))
	fmt.Printf("Admin Token:         %s\n", MaskSecret(c.AdminToken))
	if c.TLSCert != "" && c.TLSKey != "" {
		fmt.Printf("Control TLS:         enabled (%s)\n", c.TLSCert)
	} else {
		fmt.Printf("Control TLS:         disabled (plaintext TCP - dev only)\n")
	}
	fmt.Println("============================================================")
}

// envStr/envInt/envFloat/envDuration implement CLI flag > env var > default.
// Trade-off: comparing flagVal != defVal is simple and dependency-free, though
// explicitly passing the exact default value on the CLI won't override a set env var.
func envStr(key, flagVal, defVal string) string {
	if flagVal != defVal {
		return flagVal
	}
	if v := os.Getenv(key); v != "" {
		return v
	}
	return flagVal
}

func envInt(key string, flagVal, defVal int) int {
	if flagVal != defVal {
		return flagVal
	}
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return flagVal
}

func envFloat(key string, flagVal, defVal float64) float64 {
	if flagVal != defVal {
		return flagVal
	}
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
	}
	return flagVal
}

func envDuration(key string, flagVal, defVal time.Duration) time.Duration {
	if flagVal != defVal {
		return flagVal
	}
	if v := os.Getenv(key); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return flagVal
}

/*
Real-world picture (settings as knobs instead of hardcoded constants):

Instead of editing Go code every time you move from your laptop to a cloud server,
ports, domains, and limits are resolved in one predictable order:
  CLI flag  >  environment variable  >  safe default.

Flags are handy for quick local runs (e.g. -domain local.dev), while env vars fit
Docker and cloud deployments. On startup, PrintBanner shows active settings with
secrets masked (MaskSecret/MaskDSN) so passwords never leak into shared logs.
*/
