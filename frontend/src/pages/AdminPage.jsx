import React, { useState } from 'react';
import { adminAPI } from '../api/client.js';
import CodeBlock from '../components/CodeBlock.jsx';

function parsePrometheusSummary(text) {
  const rows = [];
  if (!text) return rows;
  const lines = text.split('\n');
  for (const line of lines) {
    if (!line || line.startsWith('#')) continue;
    if (
      line.startsWith('ngrok_') ||
      line.startsWith('tunnel_') ||
      line.startsWith('go_goroutines')
    ) {
      const idx = line.lastIndexOf(' ');
      if (idx > 0) {
        rows.push({ metric: line.slice(0, idx), value: line.slice(idx + 1) });
      }
    }
  }
  return rows.slice(0, 14);
}

export default function AdminPage({ serverBase, onServerBaseChange }) {
  const [adminToken, setAdminToken] = useState('');
  const [tab, setTab] = useState('approvals');
  const [status, setStatus] = useState(null);
  const [health, setHealth] = useState(null);
  const [metricsRows, setMetricsRows] = useState([]);
  const [tunnels, setTunnels] = useState([]);
  const [requests, setRequests] = useState([]);
  const [tokens, setTokens] = useState([]);
  const [newEmail, setNewEmail] = useState('');
  const [mintedToken, setMintedToken] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const loadAll = async (e) => {
    if (e) e.preventDefault();
    if (!adminToken.trim()) {
      setError('Enter TUNNEL_ADMIN_TOKEN to unlock server operations.');
      return;
    }
    setError('');
    setLoading(true);
    try {
      const [st, tun, reqs, toks, hlth, promText] = await Promise.all([
        adminAPI.getStatus(serverBase, adminToken),
        adminAPI.getTunnels(serverBase, adminToken),
        adminAPI.getAccessRequests(serverBase, adminToken),
        adminAPI.getTokens(serverBase, adminToken).catch(() => ({ tokens: [] })),
        adminAPI.getHealth(serverBase).catch(() => null),
        adminAPI.getMetricsText(serverBase).catch(() => ''),
      ]);
      setStatus(st);
      setTunnels(tun.tunnels || []);
      setRequests(reqs.requests || []);
      setTokens(toks.tokens || []);
      setHealth(hlth);
      setMetricsRows(parsePrometheusSummary(promText));
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleApprove = async (id) => {
    setError('');
    try {
      await adminAPI.approveAccessRequest(serverBase, adminToken, id);
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleReject = async (id) => {
    setError('');
    try {
      await adminAPI.rejectAccessRequest(serverBase, adminToken, id, 'Denied by admin');
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleCreateToken = async (e) => {
    e.preventDefault();
    setError('');
    setMintedToken('');
    try {
      const res = await adminAPI.createToken(serverBase, adminToken, newEmail);
      setMintedToken(res.token);
      setNewEmail('');
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleRevoke = async (id) => {
    setError('');
    try {
      await adminAPI.revokeToken(serverBase, adminToken, id);
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const pendingCount = requests.filter((r) => r.status === 'PENDING').length;

  return (
    <div>
      <div className="page-header">
        <div>
          <div className="section-kicker">Server Operator Plane</div>
          <h1 className="section-heading">Operator Console &amp; Telemetry</h1>
          <p className="section-sub">
            Approve users requesting access to Managed Servers, monitor active tunnels, inspect Prometheus telemetry,
            and manage SHA-256 API keys.
          </p>
        </div>
      </div>

      <div className="box" style={{ marginBottom: 24 }}>
        <form onSubmit={loadAll}>
          <div className="form-grid">
            <div className="field">
              <label>Admin API URL</label>
              <input value={serverBase} onChange={(e) => onServerBaseChange(e.target.value)} />
            </div>
            <div className="field">
              <label>TUNNEL_ADMIN_TOKEN (Bearer Auth)</label>
              <input
                type="password"
                value={adminToken}
                onChange={(e) => setAdminToken(e.target.value)}
                placeholder="dev-admin-token"
                required
              />
            </div>
          </div>
          <div className="btn-row">
            <button type="submit" className="btn btn-orange" disabled={loading}>
              {loading ? 'Connecting...' : status ? 'Refresh Admin Plane' : 'Connect Admin Plane ->'}
            </button>
            {status && (
              <span style={{ fontSize: 13, color: 'var(--text-secondary)' }}>
                Connected to <span className="code-inline">{status.domain_root}</span>
                {health ? ' (healthy)' : ''}
              </span>
            )}
          </div>
        </form>
        {error && <div className="notice notice-red">{error}</div>}
      </div>

      {status && (
        <div>
          <div className="grid-4">
            <div className="stat">
              <div className="stat-label">Active Tunnels</div>
              <div className="stat-val">{status.active_tunnels}</div>
            </div>
            <div className="stat">
              <div className="stat-label">Grace Period (45s)</div>
              <div className="stat-val">{status.grace_tunnels}</div>
            </div>
            <div className="stat">
              <div className="stat-label">Pending Approvals</div>
              <div className="stat-val">{pendingCount}</div>
            </div>
            <div className="stat">
              <div className="stat-label">Issued Keys</div>
              <div className="stat-val">{tokens.length}</div>
            </div>
          </div>

          <div className="subtabs">
            <button
              type="button"
              className={`subtab ${tab === 'approvals' ? 'active' : ''}`}
              onClick={() => setTab('approvals')}
            >
              Approvals &amp; Tunnels
            </button>
            <button
              type="button"
              className={`subtab ${tab === 'metrics' ? 'active' : ''}`}
              onClick={() => setTab('metrics')}
            >
              Prometheus Metrics
            </button>
            <button
              type="button"
              className={`subtab ${tab === 'tokens' ? 'active' : ''}`}
              onClick={() => setTab('tokens')}
            >
              API Keys
            </button>
          </div>

          {tab === 'approvals' && (
            <div>
              <div className="box">
                <div className="box-head">
                  <h3 className="box-title">Access Requests (Our Servers Gate)</h3>
                </div>
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>Username</th>
                        <th>Email</th>
                        <th>Status</th>
                        <th>Action</th>
                      </tr>
                    </thead>
                    <tbody>
                      {requests.length === 0 ? (
                        <tr>
                          <td colSpan="4" style={{ textAlign: 'center', color: 'var(--text-muted)' }}>
                            No access requests yet.
                          </td>
                        </tr>
                      ) : (
                        requests.map((r) => (
                          <tr key={r.id}>
                            <td><span className="code-inline">{r.username}</span></td>
                            <td>{r.email}</td>
                            <td>
                              {r.status === 'PENDING' && <span className="tag tag-yellow">PENDING</span>}
                              {r.status === 'APPROVED' && <span className="tag tag-green">APPROVED</span>}
                              {r.status === 'REJECTED' && <span className="tag tag-red">REJECTED</span>}
                            </td>
                            <td>
                              {r.status === 'PENDING' ? (
                                <div className="btn-row">
                                  <button className="btn btn-green btn-sm" onClick={() => handleApprove(r.id)}>
                                    Approve
                                  </button>
                                  <button className="btn btn-red btn-sm" onClick={() => handleReject(r.id)}>
                                    Reject
                                  </button>
                                </div>
                              ) : (
                                <span style={{ color: 'var(--text-muted)', fontSize: 12 }}>Decided</span>
                              )}
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </div>

              <div className="box">
                <div className="box-head">
                  <h3 className="box-title">Active Yamux Tunnels</h3>
                </div>
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>Subdomain</th>
                        <th>State</th>
                        <th>Client Address</th>
                      </tr>
                    </thead>
                    <tbody>
                      {tunnels.length === 0 ? (
                        <tr>
                          <td colSpan="3" style={{ textAlign: 'center', color: 'var(--text-muted)' }}>
                            No connected tunnels.
                          </td>
                        </tr>
                      ) : (
                        tunnels.map((t) => (
                          <tr key={t.subdomain}>
                            <td><span className="code-inline">{t.subdomain}</span></td>
                            <td>
                              <span className={`tag ${t.state === 'ACTIVE' ? 'tag-green' : 'tag-yellow'}`}>
                                {t.state}
                              </span>
                            </td>
                            <td>{t.client_addr}</td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
          )}

          {tab === 'metrics' && (
            <div className="box">
              <div className="box-head">
                <h3 className="box-title">Live Prometheus Scrape ({serverBase}/metrics)</h3>
              </div>
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Metric</th>
                      <th>Value</th>
                    </tr>
                  </thead>
                  <tbody>
                    {metricsRows.length === 0 ? (
                      <tr>
                        <td colSpan="2" style={{ textAlign: 'center', color: 'var(--text-muted)' }}>
                          No tunnel metrics scraped yet.
                        </td>
                      </tr>
                    ) : (
                      metricsRows.map((m) => (
                        <tr key={m.metric}>
                          <td><span className="code-inline">{m.metric}</span></td>
                          <td><strong>{m.value}</strong></td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {tab === 'tokens' && (
            <div className="box">
              <div className="box-head">
                <h3 className="box-title">API Key Management</h3>
              </div>
              <form onSubmit={handleCreateToken} className="btn-row" style={{ marginBottom: 16 }}>
                <input
                  type="email"
                  value={newEmail}
                  onChange={(e) => setNewEmail(e.target.value)}
                  placeholder="dev@team.io"
                  style={{ minWidth: 260 }}
                  required
                />
                <button type="submit" className="btn btn-orange btn-sm">Mint Key</button>
              </form>
              {mintedToken && <CodeBlock label="One-time key (SHA-256 stored)" code={mintedToken} />}

              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>ID</th>
                      <th>Email</th>
                      <th>Status</th>
                      <th>Action</th>
                    </tr>
                  </thead>
                  <tbody>
                    {tokens.length === 0 ? (
                      <tr>
                        <td colSpan="4" style={{ textAlign: 'center', color: 'var(--text-muted)' }}>
                          No keys yet.
                        </td>
                      </tr>
                    ) : (
                      tokens.map((tok) => (
                        <tr key={tok.id}>
                          <td>#{tok.id}</td>
                          <td>{tok.email}</td>
                          <td>
                            <span className={`tag ${tok.active ? 'tag-green' : 'tag-red'}`}>
                              {tok.active ? 'ACTIVE' : 'REVOKED'}
                            </span>
                          </td>
                          <td>
                            {tok.active ? (
                              <button className="btn btn-red btn-sm" onClick={() => handleRevoke(tok.id)}>
                                Revoke
                              </button>
                            ) : (
                              '-'
                            )}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>

            </div>
          )}
        </div>
      )}
    </div>
  );
}
