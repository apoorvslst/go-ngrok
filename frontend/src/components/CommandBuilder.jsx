import React, { useState } from 'react';
import CodeBlock from './CodeBlock.jsx';

const CHEATSHEET_TABS = [
  {
    id: 'start',
    label: '1. Start Tunnel',
    title: 'Daily tunnel commands',
    code: `# Save API token once (~/.tunnel.yaml, 0600 permissions)\ntunnel config add-authtoken tun_live_your_token_here\n\n# Check saved config (masked token)\ntunnel config show\n\n# Expose local Node / Python / Go app on port 3000\ntunnel http 3000 --subdomain gaurav\n\n# Expose Vite / Next.js app (fixes 403 Invalid Host Header + HMR WebSockets)\ntunnel http 5173 --subdomain demo --host-header localhost:5173`,
  },
  {
    id: 'secure',
    label: '2. Auth & TLS',
    title: 'Security flags for demos, drones, and cloud VPS',
    code: `# Protect your public URL with HTTP Basic Auth (constant-time check)\ntunnel http 3000 --subdomain demo --basic-auth client:secret123\n\n# 4G/5G Drone / Raspberry Pi (add --tls once server certs are mounted on :9000)\ntunnel http 8080 --server vps.yourdomain.com:9000 --subdomain drone1 --basic-auth control:secret123\n\n# Connect to remote VPS over encrypted TLS 1.2+ control plane\ntunnel http 3000 --server vps.yourdomain.com:9000 --subdomain gaurav --tls\n\n# Use a custom local inspector port\ntunnel http 3000 --inspector 4041`,
  },
  {
    id: 'server',
    label: '3. Run Server (VPS)',
    title: 'Quick HTTP-only server test on a Linux VM (use Docker Compose + Caddy for HTTPS)',
    code: `# Upload the compiled tunneld Linux binary to your VM, then run:\nchmod +x tunneld\nsudo setcap 'cap_net_bind_service=+ep' ./tunneld\n\n# Note: :80 plain HTTP is for quick testing; use tab 4 (Docker Stack) for wildcard HTTPS.\nTUNNEL_DOMAIN="20.1.2.3.sslip.io" \\\nTUNNEL_PUBLIC_ADDR=":80" \\\nTUNNEL_STATIC_TOKEN="<YOUR_RANDOM_TOKEN>" \\\nTUNNEL_ADMIN_TOKEN="<YOUR_ADMIN_SECRET>" \\\nnohup ./tunneld > tunneld.log 2>&1 &`,
  },
  {
    id: 'docker',
    label: '4. Docker Stack',
    title: 'Full containerized deployment (Edge Server + Postgres + Wildcard HTTPS + Prometheus)',
    code: `# Configure .env from .env.example, then launch the stack:\ndocker compose up -d --build`,
  },
  {
    id: 'download',
    label: '5. Download Binary',
    title: 'Download pre-built binaries from GitHub Releases (Linux x64/ARM64, macOS, Windows)',
    code: `# Linux / macOS / Raspberry Pi (set BINARY to tunnel-linux-amd64, tunnel-linux-arm64, or tunnel-darwin-arm64)\n$ BINARY="tunnel-linux-arm64"\n$ curl -fLO "https://github.com/apoorvslst/go-ngrok/releases/latest/download/$BINARY"\n$ chmod +x "$BINARY" && sudo mv "$BINARY" /usr/local/bin/tunnel\n\n# Windows (PowerShell)\n$ Invoke-WebRequest -Uri "https://github.com/apoorvslst/go-ngrok/releases/latest/download/tunnel-windows-amd64.exe" -OutFile "tunnel.exe"`,
  },
];

export default function CommandBuilder({ mode, modeState }) {
  const [view, setView] = useState('builder');
  const [port, setPort] = useState('3000');
  const [subdomain, setSubdomain] = useState(modeState.username || 'gaurav');
  const [serverAddr, setServerAddr] = useState('');
  const [rewriteHost, setRewriteHost] = useState(false);
  const [basicAuth, setBasicAuth] = useState('');
  const [useTLS, setUseTLS] = useState(false);
  const [tab, setTab] = useState('start');

  const effectiveServer =
    serverAddr.trim() ||
    (mode === 'managed' ? modeState.managed_server : modeState.self_hosted_server) ||
    'localhost:9000';

  const buildCommand = () => {
    const parts = ['tunnel', 'http', port || '3000'];
    if (subdomain.trim()) parts.push('--subdomain', subdomain.trim());
    if (effectiveServer && effectiveServer !== 'localhost:9000') {
      parts.push('--server', effectiveServer);
    }
    if (rewriteHost) parts.push('--host-header', `localhost:${port || '3000'}`);
    if (basicAuth.trim()) parts.push('--basic-auth', basicAuth.trim());
    if (useTLS) parts.push('--tls');
    return parts.join(' ');
  };

  const activeTab = CHEATSHEET_TABS.find((t) => t.id === tab) || CHEATSHEET_TABS[0];

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="section-heading">CLI Command Builder</h1>
          <p className="section-sub">
            Generate an exact CLI command for your local port in{' '}
            <span className="code-inline">{mode === 'managed' ? 'Our Servers' : 'Self-Hosted'}</span> mode.
          </p>
        </div>
      </div>

      <div className="subtabs">
        <button
          type="button"
          className={`subtab ${view === 'builder' ? 'active' : ''}`}
          onClick={() => setView('builder')}
        >
          Interactive Builder
        </button>
        <button
          type="button"
          className={`subtab ${view === 'reference' ? 'active' : ''}`}
          onClick={() => setView('reference')}
        >
          Command Reference
        </button>
      </div>

      {view === 'builder' ? (
        <div className="box">
          <div className="chip-row">
            {[
              { label: 'Node / Express (:3000)', p: '3000', host: false, sub: '', auth: '' },
              { label: 'Vite / React (:5173)', p: '5173', host: true, sub: '', auth: '' },
              { label: 'Next.js (:3000)', p: '3000', host: true, sub: '', auth: '' },
              { label: 'Go / FastAPI (:8000)', p: '8000', host: false, sub: '', auth: '' },
              { label: 'Drone / Raspberry Pi (:8080)', p: '8080', host: false, sub: 'drone1', auth: 'control:secret123' },
            ].map((preset) => (
              <button
                key={preset.label}
                type="button"
                className={`chip ${port === preset.p && rewriteHost === preset.host && (preset.sub ? subdomain === preset.sub : true) ? 'active' : ''}`}
                onClick={() => {
                  setPort(preset.p);
                  setRewriteHost(preset.host);
                  if (preset.sub) setSubdomain(preset.sub);
                  if (preset.auth && !basicAuth.trim()) setBasicAuth(preset.auth);
                }}
              >
                {preset.label}
              </button>
            ))}
          </div>

          <div className="form-grid">
            <div className="field">
              <label>Local Port</label>
              <input value={port} onChange={(e) => setPort(e.target.value)} placeholder="3000" />
            </div>
            <div className="field">
              <label>Subdomain</label>
              <input value={subdomain} onChange={(e) => setSubdomain(e.target.value)} placeholder="gaurav" />
            </div>
            <div className="field">
              <label>Server Address (optional)</label>
              <input
                value={serverAddr}
                onChange={(e) => setServerAddr(e.target.value)}
                placeholder={effectiveServer}
              />
            </div>
            <div className="field">
              <label>Basic Auth (optional: user:pass)</label>
              <input
                value={basicAuth}
                onChange={(e) => setBasicAuth(e.target.value)}
                placeholder="demo:secret"
              />
            </div>
          </div>

          <div className="chip-row">
            <button
              type="button"
              className={`chip ${rewriteHost ? 'active' : ''}`}
              onClick={() => setRewriteHost((v) => !v)}
            >
              {rewriteHost ? '[x]' : '[ ]'} Rewrite Host Header (Vite/Next.js)
            </button>
            <button
              type="button"
              className={`chip ${useTLS ? 'active' : ''}`}
              onClick={() => setUseTLS((v) => !v)}
            >
              {useTLS ? '[x]' : '[ ]'} Control-Plane TLS (--tls)
            </button>
          </div>

          <CodeBlock label="Ready-to-run command" code={buildCommand()} />
        </div>
      ) : (
        <div className="box">
          <div className="chip-row">
            {CHEATSHEET_TABS.map((t) => (
              <button
                key={t.id}
                type="button"
                className={`chip ${tab === t.id ? 'active' : ''}`}
                onClick={() => setTab(t.id)}
              >
                {t.label}
              </button>
            ))}
          </div>
          <CodeBlock label={activeTab.title} code={activeTab.code} />
        </div>
      )}
    </div>
  );
}
