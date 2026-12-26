package provisioner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// ProvisionRequest holds the inputs needed to spin up a dedicated self-hosted tunneld VM.
// Note: CloudAPIKey is used strictly in-memory for the cloud API call and is NEVER saved to disk.
type ProvisionRequest struct {
	CloudAPIKey  string
	Region       string
	Name         string
	CustomIP     string // Used by CustomVPSProvider when the user already has a VM (e.g. Azure Student VM)
	CustomDomain string // Optional user-owned domain (e.g. "rahul.dev"); falls back to <IP>.sslip.io if empty
	TunnelToken  string
	AdminToken   string
	UserData     string
}

// ProvisionResult contains everything the user needs on their dashboard after provisioning.
type ProvisionResult struct {
	Provider    string `json:"provider"`
	InstanceID  string `json:"instance_id"`
	PublicIP    string `json:"public_ip"`
	ServerAddr  string `json:"server_addr"`
	DomainRoot  string `json:"domain_root"`
	TunnelToken string `json:"tunnel_token"`
	AdminToken  string `json:"admin_token"`
	Status      string `json:"status"`
	SetupScript string `json:"setup_script,omitempty"`
}

// CloudProvider abstracts any cloud vendor (DigitalOcean, AWS, Azure, Custom VPS, Demo).
type CloudProvider interface {
	Name() string
	Provision(ctx context.Context, req ProvisionRequest) (*ProvisionResult, error)
}

// DigitalOceanProvider provisions a minimal Ubuntu VM directly in the user's DigitalOcean account
// using standard REST API calls (zero heavy SDK dependencies).
type DigitalOceanProvider struct {
	BaseURL      string
	HTTPClient   *http.Client
	PollInterval time.Duration
	MaxPollTries int
}

// NewDigitalOceanProvider initializes a production DigitalOcean v2 provisioner.
func NewDigitalOceanProvider() *DigitalOceanProvider {
	return &DigitalOceanProvider{
		BaseURL:      "https://api.digitalocean.com/v2",
		HTTPClient:   &http.Client{Timeout: 20 * time.Second},
		PollInterval: 3 * time.Second,
		MaxPollTries: 20,
	}
}

func (p *DigitalOceanProvider) Name() string { return "digitalocean" }

type doCreateDropletReq struct {
	Name     string   `json:"name"`
	Region   string   `json:"region"`
	Size     string   `json:"size"`
	Image    string   `json:"image"`
	UserData string   `json:"user_data"`
	Tags     []string `json:"tags"`
}

type doDropletEnvelope struct {
	Droplet struct {
		ID       int64  `json:"id"`
		Status   string `json:"status"`
		Networks struct {
			V4 []struct {
				IPAddress string `json:"ip_address"`
				Type      string `json:"type"`
			} `json:"v4"`
		} `json:"networks"`
	} `json:"droplet"`
}

func (p *DigitalOceanProvider) Provision(ctx context.Context, req ProvisionRequest) (*ProvisionResult, error) {
	if strings.TrimSpace(req.CloudAPIKey) == "" {
		return nil, errors.New("digitalocean API key is required")
	}

	region := req.Region
	if region == "" {
		region = "blr1" // Bangalore default for low latency in India
	}
	name := req.Name
	if name == "" {
		name = fmt.Sprintf("go-ngrok-%d", time.Now().Unix())
	}

	payload := doCreateDropletReq{
		Name:     name,
		Region:   region,
		Size:     "s-1vcpu-512mb-10gb",
		Image:    "ubuntu-24-04-x64",
		UserData: req.UserData,
		Tags:     []string{"go-ngrok", "self-hosted"},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/droplets", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(req.CloudAPIKey))
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("digitalocean create droplet failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("digitalocean API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var created doDropletEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		return nil, fmt.Errorf("failed to decode droplet response: %w", err)
	}
	dropletID := created.Droplet.ID
	if dropletID == 0 {
		return nil, errors.New("digitalocean returned empty droplet id")
	}

	// Poll droplet until public IPv4 is assigned
	publicIP := extractDOPublicIP(created)
	tries := p.MaxPollTries
	if tries <= 0 {
		tries = 15
	}
	interval := p.PollInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}

	for i := 0; i < tries && publicIP == ""; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}

		pollReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/droplets/%d", p.BaseURL, dropletID), nil)
		if err != nil {
			return nil, err
		}
		pollReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(req.CloudAPIKey))

		pollResp, err := p.HTTPClient.Do(pollReq)
		if err != nil {
			continue
		}
		var state doDropletEnvelope
		_ = json.NewDecoder(pollResp.Body).Decode(&state)
		_ = pollResp.Body.Close()
		publicIP = extractDOPublicIP(state)
	}

	if publicIP == "" {
		return nil, fmt.Errorf("droplet %d created but timed out waiting for public IPv4", dropletID)
	}

	domainRoot := req.CustomDomain
	if domainRoot == "" {
		domainRoot = publicIP + ".sslip.io"
	}

	return &ProvisionResult{
		Provider:    p.Name(),
		InstanceID:  fmt.Sprintf("%d", dropletID),
		PublicIP:    publicIP,
		ServerAddr:  publicIP + ":9000",
		DomainRoot:  domainRoot,
		TunnelToken: req.TunnelToken,
		AdminToken:  req.AdminToken,
		Status:      "PROVISIONED",
	}, nil
}

func extractDOPublicIP(env doDropletEnvelope) string {
	for _, n := range env.Droplet.Networks.V4 {
		if n.Type == "public" && n.IPAddress != "" {
			return n.IPAddress
		}
	}
	return ""
}

// CustomVPSProvider lets students/developers bring any existing free VM (Azure Student / Oracle / EC2)
// by supplying its public IP, generating a fresh tun_live_... token and exact bootstrap script.
type CustomVPSProvider struct{}

func (p *CustomVPSProvider) Name() string { return "custom-vps" }

func (p *CustomVPSProvider) Provision(_ context.Context, req ProvisionRequest) (*ProvisionResult, error) {
	ip := strings.TrimSpace(req.CustomIP)
	if net.ParseIP(ip) == nil {
		return nil, fmt.Errorf("invalid public IP address %q", ip)
	}
	domainRoot := req.CustomDomain
	if domainRoot == "" {
		domainRoot = ip + ".sslip.io"
	}
	return &ProvisionResult{
		Provider:    p.Name(),
		InstanceID:  "vps-" + strings.ReplaceAll(ip, ".", "-"),
		PublicIP:    ip,
		ServerAddr:  ip + ":9000",
		DomainRoot:  domainRoot,
		TunnelToken: req.TunnelToken,
		AdminToken:  req.AdminToken,
		Status:      "READY_TO_RUN",
		SetupScript: req.UserData,
	}, nil
}

// DemoProvider simulates a BYOC cloud spin-up locally for demos and testing without spending cloud credits.
type DemoProvider struct{}

func (p *DemoProvider) Name() string { return "demo" }

func (p *DemoProvider) Provision(_ context.Context, req ProvisionRequest) (*ProvisionResult, error) {
	if len(strings.TrimSpace(req.CloudAPIKey)) < 6 {
		return nil, errors.New("enter any demo cloud API key (min 6 chars)")
	}
	domainRoot := req.CustomDomain
	if domainRoot == "" {
		domainRoot = "127.0.0.1.sslip.io"
	}
	return &ProvisionResult{
		Provider:    p.Name(),
		InstanceID:  fmt.Sprintf("demo-vm-%d", time.Now().Unix()%10000),
		PublicIP:    "127.0.0.1",
		ServerAddr:  "localhost:9000",
		DomainRoot:  domainRoot,
		TunnelToken: req.TunnelToken,
		AdminToken:  req.AdminToken,
		Status:      "DEMO_PROVISIONED",
		SetupScript: req.UserData,
	}, nil
}
