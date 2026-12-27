import React, { useMemo, useState } from 'react';
import { localAPI } from '../api/client.js';
import CodeBlock from '../components/CodeBlock.jsx';

const WEBHOOK_PRESETS = [
  {
    id: 'stripe',
    label: 'Stripe Payment',
    method: 'POST',
    path: '/webhooks/stripe',
    headers: {
      'Content-Type': 'application/json',
      'Stripe-Signature': 't=1735240000,v1=demo_sig_9f8a7c',
    },
    body: JSON.stringify(
      {
        id: 'evt_3Qx92K2eZvKYlo2C',
        type: 'payment_intent.succeeded',
        data: { object: { amount: 4999, currency: 'usd', status: 'succeeded' } },
      },
      null,
      2
    ),
  },
  {
    id: 'razorpay',
    label: 'Razorpay Capture',
    method: 'POST',
    path: '/webhooks/razorpay',
    headers: {
      'Content-Type': 'application/json',
      'X-Razorpay-Event-Id': 'evt_rzp_82a1',
    },
    body: JSON.stringify(
      {
        event: 'payment.captured',
        payload: { payment: { entity: { id: 'pay_Q19x2', amount: 19900, currency: 'INR' } } },
      },
      null,
      2
    ),
  },
  {
    id: 'github',
    label: 'GitHub Push',
    method: 'POST',
    path: '/webhooks/github',
    headers: {
      'Content-Type': 'application/json',
      'X-GitHub-Event': 'push',
    },
    body: JSON.stringify(
      {
        ref: 'refs/heads/main',
        repository: { full_name: 'apoorvslst/go-ngrok' },
        pusher: { name: 'gaurav' },
      },
      null,
      2
    ),
  },
  {
    id: 'health',
    label: 'GET /health',
    method: 'GET',
    path: '/health',
    headers: { Accept: 'application/json' },
    body: '',
  },
];

function toCurl(req) {
  const parts = [`curl -X ${req.method}`];
  Object.entries(req.headers || {}).forEach(([k, v]) => {
    if (k.toLowerCase() !== 'host') {
      parts.push(`-H "${k}: ${v}"`);
    }
  });
  if (req.request_body) {
    const escaped = req.request_body.replace(/'/g, "'\\''");
    parts.push(`-d '${escaped}'`);
  }
  parts.push(`http://localhost:3000${req.path}`);
  return parts.join(' \\\n  ');
}

export default function InspectorPage({ localBase, requests, localOnline, onRefresh }) {
  const [view, setView] = useState('traffic');
  const [selected, setSelected] = useState(null);
  const [replayMsg, setReplayMsg] = useState('');
  const [replayingId, setReplayingId] = useState('');

  // Filters
  const [searchPath, setSearchPath] = useState('');
  const [methodFilter, setMethodFilter] = useState('ALL');
  const [statusFilter, setStatusFilter] = useState('ALL');

  // Webhook Relay Studio state
  const [relayMethod, setRelayMethod] = useState(WEBHOOK_PRESETS[0].method);
  const [relayPath, setRelayPath] = useState(WEBHOOK_PRESETS[0].path);
  const [relayHeaders, setRelayHeaders] = useState(JSON.stringify(WEBHOOK_PRESETS[0].headers, null, 2));
  const [relayBody, setRelayBody] = useState(WEBHOOK_PRESETS[0].body);
  const [relaying, setRelaying] = useState(false);
  const [relayResult, setRelayResult] = useState(null);

  const loadPreset = (preset) => {
    setRelayMethod(preset.method);
    setRelayPath(preset.path);
    setRelayHeaders(JSON.stringify(preset.headers, null, 2));
    setRelayBody(preset.body);
    setRelayResult(null);
  };

  const loadIntoRelay = (req) => {
    setRelayMethod(req.method || 'POST');
    setRelayPath(req.path || '/webhook');
    setRelayHeaders(JSON.stringify(req.headers || { 'Content-Type': 'application/json' }, null, 2));
    setRelayBody(req.request_body || '');
    setRelayResult(null);
    setView('relay');
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  const handleFireRelay = async (e) => {
    e.preventDefault();
    setRelaying(true);
    setRelayResult(null);
    let parsedHeaders = { 'Content-Type': 'application/json' };
    try {
      if (relayHeaders.trim()) parsedHeaders = JSON.parse(relayHeaders);
    } catch {
      setRelayResult({ error: 'Headers must be valid JSON object.' });
      setRelaying(false);
      return;
    }

    try {
      const res = await localAPI.relayWebhook(
        {
          method: relayMethod,
          path: relayPath,
          headers: parsedHeaders,
          body: relayBody,
        },
        localBase
      );
      setRelayResult(res);
      onRefresh();
    } catch (err) {
      setRelayResult({ error: err.message });
    } finally {
      setRelaying(false);
    }
  };

  const handleReplay = async (id, e) => {
    e.stopPropagation();
    setReplayingId(id);
    setReplayMsg('');
    try {
      const res = await localAPI.replayRequest(id, localBase);
      setReplayMsg(`Replayed ${id} -> HTTP ${res.status_code} (${res.duration_ms}ms)`);
      onRefresh();
    } catch (err) {
      setReplayMsg(`Replay failed: ${err.message}`);
    } finally {
      setReplayingId('');
    }
  };

  const filteredRequests = useMemo(() => {
    return requests.filter((req) => {
      if (methodFilter !== 'ALL' && req.method !== methodFilter) return false;
      if (searchPath.trim() && !(req.path || '').toLowerCase().includes(searchPath.trim().toLowerCase())) {
        return false;
      }
      if (statusFilter === '2xx' && !(req.status_code >= 200 && req.status_code < 300)) return false;
      if (statusFilter === '4xx' && !(req.status_code >= 400 && req.status_code < 500)) return false;
      if (statusFilter === '5xx' && !(req.status_code >= 500)) return false;
      return true;
    });
  }, [requests, methodFilter, searchPath, statusFilter]);

  const statusTag = (code) => {
    if (!code) return <span className="tag tag-dim">pending</span>;
    if (code >= 500) return <span className="tag tag-red">{code}</span>;
    if (code >= 400) return <span className="tag tag-yellow">{code}</span>;
    return <span className="tag tag-green">{code}</span>;
  };

  return (
    <div>
      <div className="page-header">
        <div>
          <div className="section-kicker">Local Traffic Workbench</div>
          <h1 className="section-heading">Traffic Inspector &amp; Webhook Relay</h1>
          <p className="section-sub">
            Inspect captured HTTP payloads (1MB bounded capture), fire simulated webhooks directly to your local port,
            modify and replay requests, or export any event as <span className="code-inline">curl</span>.
          </p>
        </div>
        <button className="btn btn-outline btn-sm" onClick={onRefresh}>
          Refresh
        </button>
      </div>

      <div className="subtabs">
        <button
          type="button"
          className={`subtab ${view === 'traffic' ? 'active' : ''}`}
          onClick={() => setView('traffic')}
        >
          Live Traffic ({requests.length})
        </button>
        <button
          type="button"
          className={`subtab ${view === 'relay' ? 'active' : ''}`}
          onClick={() => setView('relay')}
        >
          Webhook Relay Studio
        </button>
      </div>

      {view === 'relay' ? (
        <div className="box">
          <div className="box-head">
            <h3 className="box-title">Simulate &amp; Relay Webhook Payload</h3>
            <div className="chip-row" style={{ marginBottom: 0 }}>
              {WEBHOOK_PRESETS.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  className={`chip ${relayPath === p.path ? 'active' : ''}`}
                  onClick={() => loadPreset(p)}
                >
                  {p.label}
                </button>
              ))}
            </div>
          </div>

          <form onSubmit={handleFireRelay}>
            <div className="form-grid" style={{ gridTemplateColumns: '150px 1fr' }}>
              <div className="field">
                <label>Method</label>
                <select value={relayMethod} onChange={(e) => setRelayMethod(e.target.value)}>
                  <option value="POST">POST</option>
                  <option value="GET">GET</option>
                  <option value="PUT">PUT</option>
                  <option value="PATCH">PATCH</option>
                  <option value="DELETE">DELETE</option>
                </select>
              </div>
              <div className="field">
                <label>Target Path</label>
                <input value={relayPath} onChange={(e) => setRelayPath(e.target.value)} placeholder="/webhooks/stripe" />
              </div>
            </div>

            <div className="grid-2" style={{ marginBottom: 20 }}>
              <div className="field">
                <label>Request Headers (JSON)</label>
                <textarea
                  rows={7}
                  value={relayHeaders}
                  onChange={(e) => setRelayHeaders(e.target.value)}
                />
              </div>
              <div className="field">
                <label>Request Body (JSON / Raw)</label>
                <textarea
                  rows={7}
                  value={relayBody}
                  onChange={(e) => setRelayBody(e.target.value)}
                />
              </div>
            </div>

            <div className="btn-row">
              <button type="submit" className="btn btn-orange" disabled={relaying || !localOnline}>
                {relaying ? 'Relaying...' : 'Fire Webhook Relay ->'}
              </button>
              <button type="button" className="btn btn-outline" onClick={() => setView('traffic')}>
                View Captured Traffic ({requests.length})
              </button>
              {!localOnline && (
                <span style={{ color: 'var(--text-muted)', fontSize: 12, fontFamily: 'var(--font-mono)' }}>
                  Start `tunnel http 3000` to enable live local relay
                </span>
              )}
            </div>
          </form>

          {relayResult && (
            <div className={`notice ${relayResult.error ? 'notice-red' : relayResult.status === 'ok' ? 'notice-green' : 'notice-yellow'}`}>
              {relayResult.error ? (
                relayResult.error
              ) : (
                <div>
                  <strong>HTTP {relayResult.status_code}</strong> ({relayResult.duration_ms}ms) - Captured ID:{' '}
                  <span className="code-inline">{relayResult.id}</span>
                  {relayResult.note ? ` - ${relayResult.note}` : ''}
                </div>
              )}
            </div>
          )}
        </div>
      ) : (
        <div>
          <div className="btn-row" style={{ justifyContent: 'space-between', marginBottom: 20 }}>
            <div className="chip-row" style={{ marginBottom: 0 }}>
              {['ALL', 'GET', 'POST', 'PUT', 'DELETE'].map((m) => (
                <button
                  key={m}
                  type="button"
                  className={`chip ${methodFilter === m ? 'active' : ''}`}
                  onClick={() => setMethodFilter(m)}
                >
                  {m}
                </button>
              ))}
              {['ALL', '2xx', '4xx', '5xx'].map((s) => (
                <button
                  key={s}
                  type="button"
                  className={`chip ${statusFilter === s ? 'active' : ''}`}
                  onClick={() => setStatusFilter(s)}
                >
                  {s === 'ALL' ? 'ANY STATUS' : s}
                </button>
              ))}
            </div>
            <input
              type="text"
              value={searchPath}
              onChange={(e) => setSearchPath(e.target.value)}
              placeholder="Filter path (e.g. /webhook)"
              style={{ minWidth: 230 }}
            />
          </div>

          {replayMsg && <div className="notice notice-green" style={{ marginBottom: 18 }}>{replayMsg}</div>}

          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Time</th>
                  <th>Method</th>
                  <th>Path</th>
                  <th>Status</th>
                  <th>Latency</th>
                  <th>Size</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {filteredRequests.length === 0 ? (
                  <tr>
                    <td colSpan="7" style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 36 }}>
                      {requests.length === 0 ? (
                        <div>
                          <div style={{ marginBottom: 14 }}>No captured traffic yet.</div>
                          <button className="btn btn-orange btn-sm" onClick={() => setView('relay')}>
                            Open Webhook Relay Studio -&gt;
                          </button>
                        </div>
                      ) : (
                        'No requests match your current filter.'
                      )}
                    </td>
                  </tr>
                ) : (
                  filteredRequests.map((req) => (
                    <tr
                      key={req.id}
                      onClick={() => setSelected(req)}
                      style={{
                        cursor: 'pointer',
                        background: selected?.id === req.id ? 'var(--accent-soft)' : undefined,
                      }}
                    >
                      <td>{new Date(req.timestamp).toLocaleTimeString()}</td>
                      <td><span className="tag tag-orange">{req.method}</span></td>
                      <td><span className="code-inline">{req.path}</span></td>
                      <td>{statusTag(req.status_code)}</td>
                      <td>{req.duration_ms ? `${req.duration_ms}ms` : '-'}</td>
                      <td>
                        {req.body_length || 0} B {req.is_truncated ? '(1MB cap)' : ''}
                      </td>
                      <td>
                        <div className="btn-row">
                          <button
                            className="btn btn-orange btn-sm"
                            disabled={replayingId === req.id}
                            onClick={(e) => handleReplay(req.id, e)}
                          >
                            {replayingId === req.id ? '...' : 'Replay'}
                          </button>
                          <button
                            className="btn btn-outline btn-sm"
                            onClick={(e) => {
                              e.stopPropagation();
                              loadIntoRelay(req);
                            }}
                          >
                            Edit &amp; Relay
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          {selected && (
            <div className="box" style={{ marginTop: 24 }}>
              <div className="box-head">
                <h3 className="box-title">
                  {selected.method} {selected.path} ({selected.id})
                </h3>
                <div className="btn-row">
                  <button className="btn btn-orange btn-sm" onClick={() => loadIntoRelay(selected)}>
                    Edit &amp; Replay
                  </button>
                  <button className="btn btn-outline btn-sm" onClick={() => setSelected(null)}>
                    Close
                  </button>
                </div>
              </div>
              <div className="grid-2">
                <CodeBlock label="Request Headers" code={JSON.stringify(selected.headers || {}, null, 2)} />
                <CodeBlock label="Request Body (up to 1MB)" code={selected.request_body || '(empty)'} />
              </div>
              {selected.response_body && (
                <CodeBlock label={`Response Preview (HTTP ${selected.status_code})`} code={selected.response_body} />
              )}
              <CodeBlock label="Copy as cURL" code={toCurl(selected)} />
            </div>
          )}
        </div>
      )}
    </div>
  );
}
