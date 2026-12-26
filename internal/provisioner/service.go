package provisioner

import (
	"context"
	"fmt"
	"strings"

	"github.com/apoorvslst/go-ngrok/internal/config"
)

// Service orchestrates Flow 2 (Self-Hosted BYOC):
// 1. Generates fresh tun_live_... and admin tokens locally.
// 2. Renders the cloud-init script that deploys tunneld on the user's cloud VM.
// 3. Calls the chosen CloudProvider (DigitalOcean / Custom VPS / Demo).
// 4. Saves the resulting ServerAddr + TunnelToken into ~/.tunnel.yaml (0600 perms)
//    while NEVER persisting the user's CloudAPIKey.
type Service struct {
	providers   map[string]CloudProvider
	configPath  string
	dockerImage string
}

// NewService creates a provisioner service with built-in providers registered.
func NewService(configPath string) *Service {
	s := &Service{
		providers:   make(map[string]CloudProvider),
		configPath:  configPath,
		dockerImage: DefaultTunneldImage,
	}
	s.Register(NewDigitalOceanProvider())
	s.Register(&CustomVPSProvider{})
	s.Register(&DemoProvider{})
	return s
}

// Register adds or overrides a CloudProvider implementation by name.
func (s *Service) Register(p CloudProvider) {
	s.providers[strings.ToLower(p.Name())] = p
}

// DeploySelfHosted provisions a dedicated tunneld server and saves the client profile locally.
func (s *Service) DeploySelfHosted(ctx context.Context, providerName string, req ProvisionRequest) (*ProvisionResult, error) {
	p, ok := s.providers[strings.ToLower(strings.TrimSpace(providerName))]
	if !ok {
		return nil, fmt.Errorf("unsupported provider %q (supported: digitalocean, custom-vps, demo)", providerName)
	}

	validDomain, err := ValidateDomain(req.CustomDomain)
	if err != nil {
		return nil, err
	}
	req.CustomDomain = validDomain

	if req.TunnelToken == "" {
		tok, err := GenerateTunnelToken()
		if err != nil {
			return nil, err
		}
		req.TunnelToken = tok
	}
	if req.AdminToken == "" {
		adm, err := GenerateAdminToken()
		if err != nil {
			return nil, err
		}
		req.AdminToken = adm
	}
	if req.UserData == "" {
		req.UserData = GenerateCloudInitScriptWithDomain(req.TunnelToken, req.AdminToken, req.CustomDomain, s.dockerImage)
	}

	result, err := p.Provision(ctx, req)
	if err != nil {
		return nil, err
	}

	// Auto-save the self-hosted server & tunnel token to ~/.tunnel.yaml (0600).
	// CloudAPIKey is intentionally discarded and NEVER written to disk.
	cfgPath := s.configPath
	if cfgPath == "" {
		if defaultPath, err := config.DefaultConfigPath(); err == nil {
			cfgPath = defaultPath
		}
	}
	if cfgPath != "" {
		userCfg, _ := config.LoadUserConfig(cfgPath)
		userCfg.Mode = config.ModeSelfHosted
		userCfg.Server = result.ServerAddr
		userCfg.AuthToken = result.TunnelToken
		if err := config.SaveUserConfig(cfgPath, userCfg); err != nil {
			return nil, fmt.Errorf("provisioned server %s, but failed saving ~/.tunnel.yaml: %w", result.ServerAddr, err)
		}
	}

	return result, nil
}
