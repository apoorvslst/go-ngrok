package config

import "testing"

func TestLoadClientConfig_PriorityCascade(t *testing.T) {
	// 1. Env var overrides default when flag is left at default
	t.Setenv("TUNNEL_SERVER", "vps.tunnel.dev:9000")
	t.Setenv("TUNNEL_TOKEN", "tun_live_secret")
	t.Setenv("TUNNEL_BASIC_AUTH", "drone:secretpass")

	cfg := LoadClientConfig(DefaultServerAddr, DefaultAuthToken, 3000, "", "", "", DefaultInspector)

	if cfg.ServerAddr != "vps.tunnel.dev:9000" {
		t.Errorf("expected env ServerAddr, got %q", cfg.ServerAddr)
	}
	if cfg.Token != "tun_live_secret" {
		t.Errorf("expected env Token, got %q", cfg.Token)
	}
	if cfg.BasicAuth != "drone:secretpass" {
		t.Errorf("expected env BasicAuth, got %q", cfg.BasicAuth)
	}

	// 2. Explicit CLI flag overrides env var
	cfgOverride := LoadClientConfig("127.0.0.1:9000", "cli-override-token", 5173, "demo", "localhost:5173", "u:p", ":4041")

	if cfgOverride.ServerAddr != "127.0.0.1:9000" {
		t.Errorf("expected explicit flag ServerAddr, got %q", cfgOverride.ServerAddr)
	}
	if cfgOverride.Token != "cli-override-token" {
		t.Errorf("expected explicit flag Token, got %q", cfgOverride.Token)
	}
	if cfgOverride.HostHeader != "localhost:5173" {
		t.Errorf("expected HostHeader localhost:5173, got %q", cfgOverride.HostHeader)
	}
}