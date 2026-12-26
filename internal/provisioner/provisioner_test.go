package provisioner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apoorvslst/go-ngrok/internal/config"
)

func TestGenerateCloudInitScript_ContainsTokensAndSSLIP(t *testing.T) {
	tok, err := GenerateTunnelToken()
	if err != nil {
		t.Fatalf("GenerateTunnelToken failed: %v", err)
	}
	if !strings.HasPrefix(tok, "tun_live_") || len(tok) != len("tun_live_")+64 {
		t.Fatalf("unexpected token format: %q", tok)
	}

	script := GenerateCloudInitScript(tok, "adm_test123", "")
	for _, want := range []string{tok, "adm_test123", ".sslip.io", "9000:9000", "80:80"} {
		if !strings.Contains(script, want) {
			t.Errorf("expected cloud-init script to contain %q", want)
		}
	}
}

func TestDigitalOceanProvider_AndConfigSave_NeverPersistsCloudKey(t *testing.T) {
	pollCount := 0
	mockDO := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer do_secret_cloud_key_123" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/droplets" {
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"droplet": map[string]any{"id": 99001, "status": "new"},
			})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/droplets/99001" {
			pollCount++
			if pollCount == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"droplet": map[string]any{"id": 99001, "status": "new"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"droplet": map[string]any{
					"id":     99001,
					"status": "active",
					"networks": map[string]any{
						"v4": []map[string]any{
							{"ip_address": "143.110.22.5", "type": "public"},
						},
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockDO.Close()

	cfgFile := filepath.Join(t.TempDir(), ".tunnel.yaml")
	svc := NewService(cfgFile)
	svc.Register(&DigitalOceanProvider{
		BaseURL:      mockDO.URL,
		HTTPClient:   mockDO.Client(),
		PollInterval: 5 * time.Millisecond,
		MaxPollTries: 5,
	})

	res, err := svc.DeploySelfHosted(context.Background(), "digitalocean", ProvisionRequest{
		CloudAPIKey: "do_secret_cloud_key_123",
		Region:      "blr1",
	})
	if err != nil {
		t.Fatalf("DeploySelfHosted failed: %v", err)
	}
	if res.ServerAddr != "143.110.22.5:9000" {
		t.Errorf("expected ServerAddr 143.110.22.5:9000, got %q", res.ServerAddr)
	}
	if res.DomainRoot != "143.110.22.5.sslip.io" {
		t.Errorf("expected DomainRoot 143.110.22.5.sslip.io, got %q", res.DomainRoot)
	}
	if !strings.HasPrefix(res.TunnelToken, "tun_live_") {
		t.Errorf("expected tun_live_ token, got %q", res.TunnelToken)
	}

	// Verify ~/.tunnel.yaml saved server + tunnel token, and NEVER leaked cloud API key
	saved, err := config.LoadUserConfig(cfgFile)
	if err != nil {
		t.Fatalf("LoadUserConfig failed: %v", err)
	}
	if saved.Server != "143.110.22.5:9000" || saved.AuthToken != res.TunnelToken {
		t.Fatalf("saved config mismatch: %+v", saved)
	}
	rawBytes, _ := os.ReadFile(cfgFile)
	if strings.Contains(string(rawBytes), "do_secret_cloud_key_123") {
		t.Fatalf("SECURITY VIOLATION: CloudAPIKey must never be persisted to disk!")
	}
}

func TestCustomVPSProvider(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), ".tunnel.yaml")
	svc := NewService(cfgFile)

	res, err := svc.DeploySelfHosted(context.Background(), "custom-vps", ProvisionRequest{
		CustomIP: "20.1.2.3",
	})
	if err != nil {
		t.Fatalf("CustomVPS failed: %v", err)
	}
	if res.ServerAddr != "20.1.2.3:9000" || res.DomainRoot != "20.1.2.3.sslip.io" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.Contains(res.SetupScript, res.TunnelToken) {
		t.Errorf("expected setup script to contain generated tunnel token")
	}
}

func TestCustomDomain_ValidAndInjectionBlocked(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), ".tunnel.yaml")
	svc := NewService(cfgFile)

	// 1. Valid custom domain overrides sslip.io in result and cloud-init script
	res, err := svc.DeploySelfHosted(context.Background(), "custom-vps", ProvisionRequest{
		CustomIP:     "20.1.2.3",
		CustomDomain: "  Rahul.Dev  ",
	})
	if err != nil {
		t.Fatalf("expected valid custom domain to succeed, got %v", err)
	}
	if res.DomainRoot != "rahul.dev" {
		t.Fatalf("expected DomainRoot rahul.dev, got %q", res.DomainRoot)
	}
	if !strings.Contains(res.SetupScript, `TUNNEL_DOMAIN="rahul.dev"`) || strings.Contains(res.SetupScript, "sslip.io") {
		t.Fatalf("expected cloud-init script to use custom domain rahul.dev, got:\n%s", res.SetupScript)
	}

	// 2. Shell injection in custom domain MUST be rejected
	if _, err := svc.DeploySelfHosted(context.Background(), "custom-vps", ProvisionRequest{
		CustomIP:     "20.1.2.3",
		CustomDomain: `rahul.dev"; rm -rf /`,
	}); err == nil {
		t.Fatalf("expected shell-injection domain to be rejected")
	}
}
