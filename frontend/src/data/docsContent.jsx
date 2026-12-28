import React from 'react';
import CodeBlock from '../components/CodeBlock.jsx';
import {
  SystemOverviewDiagram,
  MultiplexingDiagram,
  DualModeFlowDiagram,
} from '../components/ArchDiagrams.jsx';

export const DOC_ITEMS = [
  { id: 'introduction', title: 'Introduction' },
  { id: 'how-to-use', title: 'How to Use' },
  { id: 'architecture', title: 'System Architecture' },
  { id: 'reference', title: 'CLI & Error Reference' },
];

export const DOC_PAGES = {
  introduction: {
    title: 'What is GoRoK?',
    lead:
      'GoRoK is a free, open-source reverse tunnel written in Go. It gives any local port on your laptop a public URL without changing router settings, firewall rules, or VPN configs.',
    sections: [
      {
        id: 'what-it-does',
        heading: 'The Problem It Solves',
        content: (
          <>
            <p className="doc-p">
              When you build a web app or backend on your laptop, it runs on <span className="code-inline">localhost:3000</span>.
              Nobody outside your Wi-Fi network can reach it because routers block incoming connections by default.
            </p>
            <p className="doc-p">
              GoRoK solves this with one command. You run a single binary on your machine, and GoRoK gives you a
              public link that forwards web requests and WebSockets directly to your local port.
            </p>
            <CodeBlock
              label="gorok-session"
              code={`$ tunnel http 3000 --subdomain demo\n========================================\nStatus:          ONLINE\nPublic URL:      https://demo.yourdomain.com\nForwarding to:   http://localhost:3000\nInspector UI:    http://localhost:4040`}
            />
          </>
        ),
      },
      {
        id: 'why-gorok',
        heading: 'Why Use GoRoK?',
        content: (
          <ul className="doc-ul">
            <li>
              <strong>Self-Hosted by Default:</strong> Run the server on your own cloud VM (DigitalOcean, Azure
              Student, Oracle Free Tier, or any Linux server). Your traffic never passes through a third-party company.
            </li>
            <li>
              <strong>Managed Option Built In:</strong> Do not have a server yet? Toggle to{' '}
              <strong>Our Servers</strong> in the top-right corner, request a username, and start once approved.
            </li>
            <li>
              <strong>No Random URL Limits:</strong> Pick clean, predictable subdomains and keep your own custom domain
              without paying monthly per-seat fees.
            </li>
            <li>
              <strong>Built-in Local Traffic Inspector:</strong> View every incoming HTTP request, inspect JSON
              payloads, replay webhooks with one click, and copy requests as <span className="code-inline">curl</span>.
            </li>
            <li>
              <strong>Single Binary:</strong> Pre-built binaries available on GitHub Releases for Windows, Linux (x64
              &amp; ARM64 / Raspberry Pi), and macOS with zero runtime dependencies.
            </li>
          </ul>
        ),
      },
      {
        id: 'use-cases',
        heading: 'Common Use Cases',
        content: (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Use Case</th>
                  <th>How GoRoK Helps</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td><strong>Testing Webhooks Locally</strong></td>
                  <td>Receive live Stripe, Razorpay, or GitHub webhook POSTs on <span className="code-inline">localhost</span>, inspect headers/JSON, and replay them after fixing bugs.</td>
                </tr>
                <tr>
                  <td><strong>Live Client &amp; Team Demos</strong></td>
                  <td>Share your running React, Vite, or Next.js app instantly without deploying a staging build. Add <span className="code-inline">--basic-auth</span> to lock it with a password.</td>
                </tr>
                <tr>
                  <td><strong>Mobile App Testing</strong></td>
                  <td>Connect a real Android or iOS device to your local API server over HTTPS without configuring local network IPs.</td>
                </tr>
                <tr>
                  <td><strong>Private Team Tunnels</strong></td>
                  <td>Deploy one shared edge server on your own VPS and issue revocable API keys to teammates.</td>
                </tr>
                <tr>
                  <td><strong>4G/5G Drones, Raspberry Pi &amp; Home Lab</strong></td>
                  <td>Bypass mobile CGNAT and home Wi-Fi routers to reach dashboards, MJPEG/SSE camera feeds, and live WebSocket GPS telemetry behind a password-protected HTTPS link — with auto-reconnect and grace period on signal drops.</td>
                </tr>
              </tbody>
            </table>
          </div>
        ),
      },
    ],
  },

  'how-to-use': {
    title: 'How to Use GoRoK',
    lead:
      'GoRoK supports two ways to connect: Self-Hosted on your own cloud (default) or Our Servers (admin-approved). Both use the exact same CLI commands.',
    sections: [
      {
        id: 'install',
        heading: 'Download & Install (All Platforms)',
        content: (
          <>
            <p className="doc-p">
              Download the pre-built binary for your operating system from{' '}
              <a
                href="https://github.com/apoorvslst/go-ngrok/releases/latest"
                target="_blank"
                rel="noreferrer"
              >
                GitHub Releases
              </a>
              . No Go installation or extra runtime is required.
            </p>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Platform</th>
                    <th>Client Binary</th>
                    <th>Server Binary</th>
                    <th>Works On</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td><strong>Linux (ARM64)</strong></td>
                    <td><span className="code-inline">tunnel-linux-arm64</span></td>
                    <td>Build from source</td>
                    <td>Raspberry Pi 3/4/5 (64-bit OS), ARM64 servers</td>
                  </tr>
                  <tr>
                    <td><strong>Linux (x64)</strong></td>
                    <td><span className="code-inline">tunnel-linux-amd64</span></td>
                    <td><span className="code-inline">tunneld-linux-amd64</span></td>
                    <td>Ubuntu, Debian, WSL, Cloud VMs</td>
                  </tr>
                  <tr>
                    <td><strong>macOS (Apple Silicon)</strong></td>
                    <td><span className="code-inline">tunnel-darwin-arm64</span></td>
                    <td>Build from source</td>
                    <td>Mac M1 / M2 / M3 / M4</td>
                  </tr>
                  <tr>
                    <td><strong>Windows (x64)</strong></td>
                    <td><span className="code-inline">tunnel-windows-amd64.exe</span></td>
                    <td><span className="code-inline">tunneld-windows-amd64.exe</span></td>
                    <td>Windows 10 / 11</td>
                  </tr>
                </tbody>
              </table>
            </div>

            <CodeBlock
              label="install-linux-macos-pi"
              code={`# Replace BINARY with: tunnel-linux-arm64 (Raspberry Pi), tunnel-linux-amd64, or tunnel-darwin-arm64\n$ BINARY="tunnel-linux-arm64"\n$ curl -fLO "https://github.com/apoorvslst/go-ngrok/releases/latest/download/$BINARY"\n$ chmod +x "$BINARY" && sudo mv "$BINARY" /usr/local/bin/tunnel\n$ tunnel version`}
            />

            <CodeBlock
              label="install-windows-powershell"
              code={`$ Invoke-WebRequest -Uri "https://github.com/apoorvslst/go-ngrok/releases/latest/download/tunnel-windows-amd64.exe" -OutFile "tunnel.exe"\n$ .\\tunnel.exe version`}
            />

            <p className="doc-p">
              <strong>Windows SmartScreen note:</strong> Unsigned open-source executables may trigger{' '}
              <em>&ldquo;Windows protected your PC&rdquo;</em>. Click <strong>More info &rarr; Run anyway</strong>.
            </p>

            <p className="doc-p">
              Each release also includes <span className="code-inline">SHA256SUMS.txt</span> to verify file
              integrity. If you are on an older 32-bit device (for example <span className="code-inline">armv7l</span>{' '}
              from <span className="code-inline">uname -m</span>) or Intel Mac, build from source with{' '}
              <span className="code-inline">go build -o tunnel ./cmd/client</span>.
            </p>
          </>
        ),
      },
      {
        id: 'flow-self-hosted',
        heading: 'Flow 1: Self-Hosted Mode (Default)',
        content: (
          <>
            <p className="doc-p">
              Use this mode if you want 100% control over your traffic on your own cloud VM or free Linux server.
            </p>
            <ol className="doc-ul">
              <li>Open <strong>Setup</strong> in the left sidebar (make sure <strong>Self-Hosted</strong> is selected in the top-right corner).</li>
              <li>Choose DigitalOcean (using your Cloud API key), an existing free VM IP (Azure Student / Oracle / AWS), or Local Demo mode.</li>
              <li>Optionally enter your custom domain. Leave it blank to automatically use free wildcard DNS via <span className="code-inline">sslip.io</span>.</li>
              <li>Click deploy. Your Tunnel API Key (<span className="code-inline">tun_live_...</span>) appears immediately on screen and saves locally. Your Cloud API key is never saved to disk.</li>
            </ol>
            <CodeBlock
              label="run-on-your-linux-vm"
              code={`# Quick HTTP-only test (use Docker Compose + Caddy for real wildcard HTTPS):\n$ chmod +x tunneld\n$ sudo setcap 'cap_net_bind_service=+ep' ./tunneld\n$ TUNNEL_DOMAIN="20.1.2.3.sslip.io" \\\n  TUNNEL_PUBLIC_ADDR=":80" \\\n  TUNNEL_STATIC_TOKEN="tun_live_your_key" \\\n  TUNNEL_ADMIN_TOKEN="your_admin_secret" \\\n  nohup ./tunneld > tunneld.log 2>&1 &`}
            />
            <p className="doc-p">
              For production HTTPS (required by React/Firebase apps, camera APIs, and COOP headers), deploy with{' '}
              <span className="code-inline">docker compose up -d --build</span> using your domain + Caddy DNS-01.
            </p>
          </>
        ),
      },
      {
        id: 'flow-managed',
        heading: 'Flow 2: Our Servers Mode',
        content: (
          <>
            <p className="doc-p">
              Use this mode if you do not want to manage a server yourself.
            </p>
            <ol className="doc-ul">
              <li>Click <strong>Our Servers</strong> in the top-right corner.</li>
              <li>Pick a unique username (this becomes your subdomain) and enter your email, then click <strong>Request Access</strong>.</li>
              <li>Your request stays <span className="code-inline">PENDING</span> until an admin approves it.</li>
              <li>Once approved, click <strong>Check Approval Status</strong>. Your API key is fetched and saved automatically to <span className="code-inline">~/.tunnel.yaml</span>.</li>
            </ol>
          </>
        ),
      },
      {
        id: 'expose-localhost',
        heading: 'Exposing Localhost from the CLI',
        content: (
          <>
            <p className="doc-p">
              Once you have an API key from either flow, save it once and expose any local port:
            </p>
            <CodeBlock
              label="basic-cli"
              code={`# 1. Save your API key once (~/.tunnel.yaml, 0600 permissions)\n$ tunnel config add-authtoken tun_live_your_token_here\n\n# 2. Check saved settings\n$ tunnel config show\n\n# 3. Expose a local backend on port 3000\n$ tunnel http 3000 --subdomain gaurav`}
            />
          </>
        ),
      },
      {
        id: 'everyday-recipes',
        heading: 'Common CLI Recipes',
        content: (
          <>
            <h3 className="doc-h3">Vite, React, or Next.js (Fixing 403 Invalid Host)</h3>
            <p className="doc-p">
              Frontend dev servers reject unknown Host headers for security. Add{' '}
              <span className="code-inline">--host-header</span> so GoRoK rewrites the Host header cleanly while
              keeping live-reload WebSockets working:
            </p>
            <CodeBlock
              label="frontend-dev-servers"
              code={`# Vite (port 5173)\n$ tunnel http 5173 --subdomain frontend --host-header localhost:5173\n\n# Next.js (port 3000)\n$ tunnel http 3000 --subdomain nextapp --host-header localhost:3000`}
            />

            <h3 className="doc-h3">Password-Protect a Demo &amp; Enable TLS</h3>
            <CodeBlock
              label="security-options"
              code={`# Require username and password before visitors see your app\n$ tunnel http 3000 --subdomain preview --basic-auth client:secret123\n\n# Encrypt the control tunnel with TLS 1.2+ on remote servers\n$ tunnel http 3000 --server vps.yourdomain.com:9000 --subdomain gaurav --tls`}
            />

            <h3 className="doc-h3">4G/5G Drone / Raspberry Pi (CGNAT + Telemetry + Camera)</h3>
            <p className="doc-p">
              Mobile 4G/5G SIMs block inbound connections via CGNAT. GoRoK connects outbound from the Pi, keeps live
              WebSocket GPS telemetry and MJPEG/SSE camera feeds streaming without buffering, and holds your URL during
              brief signal drops (configurable via <span className="code-inline">TUNNEL_GRACE_PERIOD</span> on the server).
            </p>
            <CodeBlock
              label="drone-raspberry-pi"
              code={`# Download tunnel-linux-arm64 (64-bit Pi OS), then run:\n$ tunnel http 8080 \\\n  --server your-server.com:9000 \\\n  --token tun_live_drone1_key \\\n  --subdomain drone1 \\\n  --basic-auth control:strongpass\n\n# Add --tls once TUNNEL_TLS_CERT and TUNNEL_TLS_KEY are configured on :9000`}
            />

            <h3 className="doc-h3">Inspecting &amp; Replaying Webhooks</h3>
            <p className="doc-p">
              While your tunnel is running, open <strong>Inspector &amp; Relay</strong> in the left sidebar. You can
              view live requests, edit headers or JSON bodies, re-send webhooks to your local port, or test with
              built-in Stripe, Razorpay, and GitHub webhook templates.
            </p>
          </>
        ),
      },
      {
        id: 'background-service',
        heading: 'Running 24/7 in the Background (Linux / Raspberry Pi)',
        content: (
          <>
            <p className="doc-p">
              On a headless Linux server or Raspberry Pi, create a <span className="code-inline">systemd</span> service
              so your tunnel starts automatically on boot and recovers if Wi-Fi drops. Replace{' '}
              <span className="code-inline">User</span>, port, subdomain, and server address with your own values:
            </p>
            <CodeBlock
              label="/etc/systemd/system/gorok.service"
              code={`[Unit]\nDescription=GoRoK Reverse Tunnel\nAfter=network-online.target\nWants=network-online.target\n\n[Service]\nUser=pi\n# Add --tls only when your server configures TUNNEL_TLS_CERT & TUNNEL_TLS_KEY on :9000\nExecStart=/usr/local/bin/tunnel http 8080 --subdomain my-device --server your-server:9000\nRestart=always\nRestartSec=5\n\n[Install]\nWantedBy=multi-user.target`}
            />
            <CodeBlock
              label="enable-service"
              code={`$ sudo systemctl daemon-reload\n$ sudo systemctl enable --now gorok\n$ sudo systemctl status gorok`}
            />
          </>
        ),
      },
    ],
  },

  architecture: {
    title: 'System Architecture',
    lead:
      'A simple explanation of how GoRoK sends public internet traffic to your laptop safely without opening any firewall ports.',
    sections: [
      {
        id: 'how-it-works',
        heading: '1. How Traffic Reaches Your Laptop',
        content: (
          <>
            <p className="doc-p">
              Home and college routers block outside computers from connecting in, but they always allow your laptop
              to connect out. GoRoK uses this simple rule:
            </p>
            <ol className="doc-ul">
              <li>Your laptop runs the GoRoK CLI and opens one outbound connection to the public GoRoK server.</li>
              <li>The server verifies your API key and registers your chosen subdomain (for example, <span className="code-inline">demo</span>).</li>
              <li>When a visitor or webhook hits <span className="code-inline">https://demo.yourdomain.com</span>, the server sends that request backward through your open connection.</li>
              <li>Your local CLI receives the request, logs a copy for the local Inspector, forwards it to <span className="code-inline">localhost:3000</span>, and streams the reply back to the visitor.</li>
            </ol>
            <SystemOverviewDiagram />
          </>
        ),
      },
      {
        id: 'multiplexing',
        heading: '2. Handling Many Requests at Once',
        content: (
          <>
            <p className="doc-p">
              Loading a single web page sends dozens of requests at the same time (HTML, JavaScript, images, API calls,
              and WebSockets). Opening a separate internet connection for every request would be slow, while handling
              them one-by-one would freeze the page.
            </p>
            <p className="doc-p">
              GoRoK uses <strong>Yamux multiplexing</strong> to run hundreds of independent virtual streams inside one
              persistent connection. Every 15 seconds, a lightweight heartbeat ping keeps the connection alive through
              routers and detects dropped Wi-Fi quickly.
            </p>
            <MultiplexingDiagram />
          </>
        ),
      },
      {
        id: 'dual-mode-arch',
        heading: '3. How Both Modes Work',
        content: (
          <>
            <p className="doc-p">
              Self-Hosted Mode and Our Servers Mode use the exact same tunneling engine. The only difference is who
              runs the edge server and how your API key is created:
            </p>
            <DualModeFlowDiagram />
          </>
        ),
      },
      {
        id: 'reliability-and-safety',
        heading: '4. Built-in Safety and Reliability',
        content: (
          <ul className="doc-ul">
            <li>
              <strong>Signal Drop Protection (Configurable Grace Period):</strong> If Wi-Fi or 4G/5G drops briefly,
              the server holds your subdomain locked to your token (default 45s; tune with{' '}
              <span className="code-inline">TUNNEL_GRACE_PERIOD=2m</span> for drones) so nobody else can steal it while
              your CLI reconnects automatically.
            </li>
            <li>
              <strong>Rate Limiting (HTTP 429):</strong> Stops traffic floods or buggy webhook loops from overwhelming
              the server or your laptop.
            </li>
            <li>
              <strong>Concurrency Limit (HTTP 503):</strong> Caps how many requests can run on one tunnel at the same
              instant so sudden spikes fail fast instead of freezing your machine.
            </li>
            <li>
              <strong>Bounded Memory Inspector:</strong> The local Inspector keeps only the latest 100 requests and
              captures up to 1 MB per body. Even if someone uploads a 200 MB file, your app gets the full file while
              Inspector RAM stays small.
            </li>
            <li>
              <strong>Hashed API Keys &amp; TLS:</strong> Production servers only store SHA-256 hashes of API keys,
              revoked keys stop working immediately, and <span className="code-inline">--tls</span> encrypts the
              control link over public Wi-Fi.
            </li>
          </ul>
        ),
      },
    ],
  },

  reference: {
    title: 'CLI & Error Reference',
    lead:
      'Quick reference for all CLI commands, flags, local config file format, and HTTP status codes.',
    sections: [
      {
        id: 'cli-commands',
        heading: 'Commands',
        content: (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Command</th>
                  <th>What It Does</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td><span className="code-inline">tunnel http &lt;port&gt;</span></td>
                  <td>Expose <span className="code-inline">localhost:&lt;port&gt;</span> to a public URL.</td>
                </tr>
                <tr>
                  <td><span className="code-inline">tunnel config add-authtoken &lt;key&gt;</span></td>
                  <td>Save your API key to <span className="code-inline">~/.tunnel.yaml</span> (owner-only <span className="code-inline">0600</span> permissions).</td>
                </tr>
                <tr>
                  <td><span className="code-inline">tunnel config show</span></td>
                  <td>Show your active mode, server address, and masked token.</td>
                </tr>
                <tr>
                  <td><span className="code-inline">tunnel version</span></td>
                  <td>Print CLI version and build details.</td>
                </tr>
              </tbody>
            </table>
          </div>
        ),
      },
      {
        id: 'cli-flags',
        heading: 'Flags & Environment Variables',
        content: (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Flag</th>
                  <th>Env Var</th>
                  <th>Description</th>
                </tr>
              </thead>
              <tbody>
                <tr><td><span className="code-inline">-s, --server</span></td><td><span className="code-inline">TUNNEL_SERVER</span></td><td>Tunnel server address</td></tr>
                <tr><td><span className="code-inline">-d, --subdomain</span></td><td><span className="code-inline">TUNNEL_SUBDOMAIN</span></td><td>Requested subdomain (3-30 lowercase letters, numbers, hyphens)</td></tr>
                <tr><td><span className="code-inline">-t, --token</span></td><td><span className="code-inline">TUNNEL_TOKEN</span></td><td>API key for this session</td></tr>
                <tr><td><span className="code-inline">--host-header</span></td><td><span className="code-inline">TUNNEL_HOST_HEADER</span></td><td>Rewrite Host header for Vite or Next.js (e.g. <span className="code-inline">localhost:5173</span>)</td></tr>
                <tr><td><span className="code-inline">--basic-auth</span></td><td><span className="code-inline">TUNNEL_BASIC_AUTH</span></td><td>Protect tunnel with username and password (<span className="code-inline">user:pass</span>)</td></tr>
                <tr><td><span className="code-inline">--tls</span></td><td>-</td><td>Encrypt the control connection using TLS 1.2+</td></tr>
                <tr><td><span className="code-inline">--inspector</span></td><td>-</td><td>Change the local inspector port</td></tr>
              </tbody>
            </table>
          </div>
        ),
      },
      {
        id: 'config-schema',
        heading: 'Config File (~/.tunnel.yaml)',
        content: (
          <>
            <p className="doc-p">
              Priority order: <strong>CLI Flags &gt; Environment Variables &gt; ~/.tunnel.yaml &gt; Defaults</strong>.
            </p>
            <CodeBlock
              label="~/.tunnel.yaml"
              code={`# Flat key: value format (matches internal/config/file_config.go)\nmode: self_hosted\nserver: 20.1.2.3:9000\nauthtoken: tun_live_your_self_hosted_key\nusername: drone1\nmanaged_server: edge.yourdomain.com:9000\nmanaged_token: tun_live_your_approved_key\nmanaged_admin_url: https://admin.yourdomain.com`}
            />
          </>
        ),
      },
      {
        id: 'http-errors',
        heading: 'HTTP Status Codes',
        content: (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Code</th>
                  <th>Cause</th>
                  <th>Fix</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td><span className="code-inline">401</span></td>
                  <td>Missing or wrong Basic Auth login</td>
                  <td>Check the <span className="code-inline">user:pass</span> passed to <span className="code-inline">--basic-auth</span>.</td>
                </tr>
                <tr>
                  <td><span className="code-inline">403</span></td>
                  <td>Vite or Next.js rejected the public Host header</td>
                  <td>Add <span className="code-inline">--host-header localhost:&lt;port&gt;</span>.</td>
                </tr>
                <tr>
                  <td><span className="code-inline">404</span></td>
                  <td>Subdomain is not connected</td>
                  <td>Check that your CLI is running and verify the subdomain name.</td>
                </tr>
                <tr>
                  <td><span className="code-inline">429</span></td>
                  <td>Too many requests per second</td>
                  <td>Slow down requests or wait for the <span className="code-inline">Retry-After</span> window.</td>
                </tr>
                <tr>
                  <td><span className="code-inline">502</span></td>
                  <td>Local app is not running on the target port</td>
                  <td>Start your local server on that port (e.g. port 3000).</td>
                </tr>
                <tr>
                  <td><span className="code-inline">503</span></td>
                  <td>Tunnel busy or reconnecting during 45s grace window</td>
                  <td>Retry in a few seconds once the tunnel stabilizes.</td>
                </tr>
              </tbody>
            </table>
          </div>
        ),
      },
    ],
  },
};
