import React from 'react';

/* Clean, Sharp-Edged SVG Architecture Diagrams (Light & Dark Mode Compatible) */

export function SystemOverviewDiagram() {
  return (
    <figure className="diagram-frame">
      <svg viewBox="0 0 820 250" width="100%" role="img" aria-label="How a public request reaches localhost through GoRoK">
        <defs>
          <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
            <path d="M 0 1 L 10 5 L 0 9 z" fill="var(--diagram-accent-stroke)" />
          </marker>
          <marker id="arrow-muted" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
            <path d="M 0 1 L 10 5 L 0 9 z" fill="var(--diagram-muted)" />
          </marker>
        </defs>

        {/* Visitor */}
        <rect x="16" y="54" width="150" height="104" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" strokeWidth="1.5" />
        <text x="91" y="84" textAnchor="middle" fill="var(--diagram-text)" fontSize="13" fontWeight="600">Visitor / Webhook</text>
        <text x="91" y="106" textAnchor="middle" fill="var(--diagram-muted)" fontSize="11">Browser, Stripe,</text>
        <text x="91" y="122" textAnchor="middle" fill="var(--diagram-muted)" fontSize="11">GitHub, Mobile App</text>
        <text x="91" y="144" textAnchor="middle" fill="var(--diagram-accent-stroke)" fontSize="11" fontFamily="monospace">https://app.domain</text>

        {/* GoRoK Server */}
        <rect x="234" y="30" width="206" height="154" rx="2" fill="var(--diagram-box-alt)" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" />
        <text x="337" y="54" textAnchor="middle" fill="var(--diagram-text)" fontSize="13" fontWeight="700">GoRoK Server</text>
        <text x="337" y="71" textAnchor="middle" fill="var(--diagram-muted)" fontSize="11">Your Cloud or Our Server</text>

        <rect x="250" y="84" width="174" height="26" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="337" y="101" textAnchor="middle" fill="var(--diagram-text)" fontSize="11.5">Public HTTPS Routing</text>

        <rect x="250" y="116" width="174" height="26" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="337" y="133" textAnchor="middle" fill="var(--diagram-text)" fontSize="11.5">Auth &amp; Rate Limits</text>

        <rect x="250" y="148" width="174" height="26" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="337" y="165" textAnchor="middle" fill="var(--diagram-text)" fontSize="11.5">Active Tunnel Sessions</text>

        {/* Firewall line */}
        <line x1="500" y1="18" x2="500" y2="236" stroke="var(--diagram-stroke)" strokeWidth="1.5" strokeDasharray="5 5" />
        <text x="500" y="12" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10.5" fontWeight="600">ROUTER / FIREWALL</text>

        {/* Laptop */}
        <rect x="532" y="30" width="272" height="202" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" strokeWidth="1.5" />
        <text x="668" y="53" textAnchor="middle" fill="var(--diagram-text)" fontSize="13" fontWeight="700">Your Laptop</text>

        <rect x="552" y="68" width="232" height="58" rx="2" fill="var(--diagram-box-alt)" stroke="var(--diagram-accent-stroke)" />
        <text x="668" y="92" textAnchor="middle" fill="var(--diagram-text)" fontSize="12.5" fontWeight="600">GoRoK CLI</text>
        <text x="668" y="111" textAnchor="middle" fill="var(--diagram-muted)" fontSize="11">Forwards traffic + records inspector logs</text>

        <rect x="552" y="156" width="108" height="58" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="606" y="180" textAnchor="middle" fill="var(--diagram-text)" fontSize="12" fontWeight="600">Your App</text>
        <text x="606" y="199" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10.5" fontFamily="monospace">localhost:3000</text>

        <rect x="676" y="156" width="108" height="58" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="730" y="180" textAnchor="middle" fill="var(--diagram-text)" fontSize="12" fontWeight="600">Inspector</text>
        <text x="730" y="199" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10.5" fontFamily="monospace">Replay &amp; Logs</text>

        {/* Arrows */}
        <line x1="166" y1="106" x2="232" y2="106" stroke="var(--diagram-accent-stroke)" strokeWidth="1.7" markerEnd="url(#arrow)" />
        <text x="199" y="97" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10">HTTPS</text>

        <line x1="550" y1="92" x2="442" y2="92" stroke="var(--diagram-accent-stroke)" strokeWidth="1.7" markerEnd="url(#arrow)" />
        <text x="496" y="82" textAnchor="middle" fill="var(--diagram-accent-stroke)" fontSize="10" fontWeight="600">1. Outbound Tunnel</text>

        <line x1="442" y1="114" x2="550" y2="114" stroke="var(--diagram-muted)" strokeWidth="1.5" strokeDasharray="4 3" markerEnd="url(#arrow-muted)" />
        <text x="496" y="130" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10">2. Incoming Requests</text>

        <line x1="606" y1="126" x2="606" y2="154" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#arrow)" />
        <line x1="730" y1="126" x2="730" y2="154" stroke="var(--diagram-muted)" strokeWidth="1.4" markerEnd="url(#arrow-muted)" />
      </svg>
      <figcaption className="diagram-caption">
        Your laptop dials out once to the GoRoK server. Public requests travel back down that open connection to your local app.
      </figcaption>
    </figure>
  );
}

export function MultiplexingDiagram() {
  return (
    <figure className="diagram-frame">
      <svg viewBox="0 0 820 198" width="100%" role="img" aria-label="Multiple requests sharing one tunnel connection">
        <defs>
          <marker id="m-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M 0 1 L 10 5 L 0 9 z" fill="var(--diagram-accent-stroke)" />
          </marker>
        </defs>

        <rect x="20" y="22" width="176" height="34" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="108" y="43" textAnchor="middle" fill="var(--diagram-text)" fontSize="11.5" fontFamily="monospace">GET /index.html</text>

        <rect x="20" y="80" width="176" height="34" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="108" y="101" textAnchor="middle" fill="var(--diagram-text)" fontSize="11.5" fontFamily="monospace">POST /webhooks/stripe</text>

        <rect x="20" y="138" width="176" height="34" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="108" y="159" textAnchor="middle" fill="var(--diagram-text)" fontSize="11.5" fontFamily="monospace">WS /live-reload</text>

        <rect x="260" y="44" width="300" height="108" rx="2" fill="var(--diagram-box-alt)" stroke="var(--diagram-accent-stroke)" strokeWidth="1.6" />
        <text x="410" y="66" textAnchor="middle" fill="var(--diagram-accent-stroke)" fontSize="12" fontWeight="700">
          One Persistent Connection (Yamux)
        </text>

        <rect x="278" y="76" width="264" height="20" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="410" y="90" textAnchor="middle" fill="var(--diagram-text)" fontSize="10.5" fontFamily="monospace">Stream 1: Page assets</text>

        <rect x="278" y="100" width="264" height="20" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="410" y="114" textAnchor="middle" fill="var(--diagram-text)" fontSize="10.5" fontFamily="monospace">Stream 2: Webhook JSON</text>

        <rect x="278" y="124" width="264" height="20" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="410" y="138" textAnchor="middle" fill="var(--diagram-text)" fontSize="10.5" fontFamily="monospace">Stream 3: Live WebSocket</text>

        <rect x="626" y="52" width="174" height="92" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" strokeWidth="1.5" />
        <text x="713" y="84" textAnchor="middle" fill="var(--diagram-text)" fontSize="13" fontWeight="600">Local Web App</text>
        <text x="713" y="106" textAnchor="middle" fill="var(--diagram-muted)" fontSize="11">Handles all requests</text>
        <text x="713" y="122" textAnchor="middle" fill="var(--diagram-muted)" fontSize="11">at the same time</text>

        <line x1="196" y1="39" x2="258" y2="82" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#m-arrow)" />
        <line x1="196" y1="97" x2="258" y2="97" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#m-arrow)" />
        <line x1="196" y1="155" x2="258" y2="114" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#m-arrow)" />
        <line x1="560" y1="98" x2="624" y2="98" stroke="var(--diagram-accent-stroke)" strokeWidth="1.7" markerEnd="url(#m-arrow)" />
      </svg>
      <figcaption className="diagram-caption">
        Instead of opening a new connection for every file or API call, GoRoK runs many parallel streams inside one open connection.
      </figcaption>
    </figure>
  );
}

export function DualModeFlowDiagram() {
  return (
    <figure className="diagram-frame">
      <svg viewBox="0 0 820 248" width="100%" role="img" aria-label="Self-Hosted mode compared with Our Servers mode">
        <defs>
          <marker id="d-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M 0 1 L 10 5 L 0 9 z" fill="var(--diagram-accent-stroke)" />
          </marker>
        </defs>

        {/* Left: Self-Hosted */}
        <rect x="16" y="14" width="378" height="220" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" />
        <text x="205" y="38" textAnchor="middle" fill="var(--diagram-accent-stroke)" fontSize="13" fontWeight="700">
          Self-Hosted Mode (Default)
        </text>

        <rect x="40" y="54" width="330" height="38" rx="2" fill="var(--diagram-box-alt)" stroke="var(--diagram-stroke)" />
        <text x="205" y="77" textAnchor="middle" fill="var(--diagram-text)" fontSize="12">1. Enter your Cloud API key or VM IP</text>

        <rect x="40" y="110" width="330" height="42" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="205" y="129" textAnchor="middle" fill="var(--diagram-text)" fontSize="12">2. Server starts on your own cloud VM</text>
        <text x="205" y="145" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10.5">Cloud key is never saved to disk</text>

        <rect x="40" y="170" width="330" height="46" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="205" y="190" textAnchor="middle" fill="var(--diagram-text)" fontSize="12">3. Get your API key &amp; run tunnel http 3000</text>
        <text x="205" y="206" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10.5">All traffic stays private on your server</text>

        <line x1="205" y1="92" x2="205" y2="108" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#d-arrow)" />
        <line x1="205" y1="152" x2="205" y2="168" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#d-arrow)" />

        {/* Right: Managed */}
        <rect x="426" y="14" width="378" height="220" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" strokeWidth="1.5" />
        <text x="615" y="38" textAnchor="middle" fill="var(--diagram-text)" fontSize="13" fontWeight="700">
          Our Servers Mode (Top-Right Switch)
        </text>

        <rect x="450" y="54" width="330" height="38" rx="2" fill="var(--diagram-box-alt)" stroke="var(--diagram-stroke)" />
        <text x="615" y="77" textAnchor="middle" fill="var(--diagram-text)" fontSize="12">1. Pick a unique username &amp; request access</text>

        <rect x="450" y="110" width="330" height="42" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="615" y="129" textAnchor="middle" fill="var(--diagram-text)" fontSize="12">2. Server admin reviews your request</text>
        <text x="615" y="145" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10.5">Status stays PENDING until approved</text>

        <rect x="450" y="170" width="330" height="46" rx="2" fill="var(--diagram-box)" stroke="var(--diagram-stroke)" />
        <text x="615" y="190" textAnchor="middle" fill="var(--diagram-text)" fontSize="12">3. Approved -&gt; key saved automatically</text>
        <text x="615" y="206" textAnchor="middle" fill="var(--diagram-muted)" fontSize="10.5">Start tunneling on our hosted server</text>

        <line x1="615" y1="92" x2="615" y2="108" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#d-arrow)" />
        <line x1="615" y1="152" x2="615" y2="168" stroke="var(--diagram-accent-stroke)" strokeWidth="1.5" markerEnd="url(#d-arrow)" />
      </svg>
      <figcaption className="diagram-caption">
        Both modes use the same CLI commands. The only difference is where the edge server runs.
      </figcaption>
    </figure>
  );
}
