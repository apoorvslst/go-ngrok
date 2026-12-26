package provisioner

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// DefaultTunneldImage is the Docker image deployed onto a user's self-hosted VM.
const DefaultTunneldImage = "ghcr.io/apoorvslst/go-ngrok-server:latest"

var (
	ErrInvalidDomain = errors.New("custom domain must be a valid DNS name (e.g. rahul.dev)")
	domainRegex      = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
)

// ValidateDomain normalizes and validates an optional custom domain (empty means auto sslip.io).
// Strict DNS regex also guarantees zero shell injection inside cloud-init scripts.
func ValidateDomain(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	if d == "" {
		return "", nil
	}
	if len(d) > 253 || !domainRegex.MatchString(d) {
		return "", ErrInvalidDomain
	}
	return d, nil
}

// GenerateTunnelToken creates a 256-bit cryptographically random API key ("tun_live_...").
func GenerateTunnelToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate tunnel token: %w", err)
	}
	return "tun_live_" + hex.EncodeToString(b), nil
}

// GenerateAdminToken creates a random admin token ("adm_...") for the user's private :9090 port.
func GenerateAdminToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate admin token: %w", err)
	}
	return "adm_" + hex.EncodeToString(b), nil
}

// GenerateCloudInitScript builds the startup script with automatic <IP>.sslip.io wildcard DNS.
func GenerateCloudInitScript(tunnelToken, adminToken, dockerImage string) string {
	return GenerateCloudInitScriptWithDomain(tunnelToken, adminToken, "", dockerImage)
}

// GenerateCloudInitScriptWithDomain builds the automated startup script injected into a user's cloud VM.
// If customDomain is non-empty (e.g. "rahul.dev"), it configures TUNNEL_DOMAIN to that domain;
// otherwise it falls back to zero-config wildcard DNS via <PUBLIC_IP>.sslip.io.
func GenerateCloudInitScriptWithDomain(tunnelToken, adminToken, customDomain, dockerImage string) string {
	if dockerImage == "" {
		dockerImage = DefaultTunneldImage
	}

	domainSetup := `# 2. Detect VM public IP for zero-config wildcard DNS via sslip.io
PUBLIC_IP=$(curl -fsSL https://api.ipify.org)
TUNNEL_DOMAIN="${PUBLIC_IP}.sslip.io"`

	if customDomain != "" {
		domainSetup = fmt.Sprintf(`# 2. Use user's custom domain (point Wildcard A record *.%s -> this VM IP)
TUNNEL_DOMAIN="%s"`, customDomain, customDomain)
	}

	return fmt.Sprintf(`#!/bin/bash
set -euo pipefail

# 1. Install Docker if not already present
if ! command -v docker >/dev/null 2>&1; then
  curl -fsSL https://get.docker.com | sh
  systemctl enable --now docker
fi

%s

# 3. Launch user's dedicated tunneld server (:80 public HTTP, :9000 Yamux control, :9090 private admin)
docker rm -f tunneld >/dev/null 2>&1 || true
docker run -d \
  --name tunneld \
  --restart unless-stopped \
  -p 80:80 \
  -p 9000:9000 \
  -p 127.0.0.1:9090:9090 \
  -e TUNNEL_CONTROL_ADDR=":9000" \
  -e TUNNEL_PUBLIC_ADDR=":80" \
  -e TUNNEL_ADMIN_ADDR=":9090" \
  -e TUNNEL_DOMAIN="${TUNNEL_DOMAIN}" \
  -e TUNNEL_STATIC_TOKEN="%s" \
  -e TUNNEL_ADMIN_TOKEN="%s" \
  %s
`, domainSetup, tunnelToken, adminToken, dockerImage)
}
