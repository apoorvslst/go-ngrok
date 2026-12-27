import React, { useEffect, useState } from 'react';
import { localAPI } from '../api/client.js';
import CodeBlock from '../components/CodeBlock.jsx';

export default function ManagedPage({ localBase, serverBase, modeState, onRefreshMode }) {
  const [username, setUsername] = useState(modeState.username || '');
  const [email, setEmail] = useState('');
  const [managedAdminUrl, setManagedAdminUrl] = useState(modeState.managed_admin_url || serverBase);
  const [managedServer, setManagedServer] = useState(modeState.managed_server || 'localhost:9000');
  const [statusData, setStatusData] = useState(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const checkStatus = async () => {
    setError('');
    try {
      const data = await localAPI.getManagedStatus(localBase);
      if (data.status && data.status !== 'NOT_REQUESTED') {
        setStatusData(data);
        if (data.status === 'APPROVED') onRefreshMode();
      }
    } catch (err) {
      setError(err.message);
    }
  };

  useEffect(() => {
    checkStatus();
  }, [localBase]);

  const handleRequestAccess = async (e) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const data = await localAPI.requestManagedAccess(
        {
          username,
          email,
          managed_admin_url: managedAdminUrl,
          managed_server: managedServer,
        },
        localBase
      );
      setStatusData(data);
      onRefreshMode();
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div>
      <div className="box">
        <div className="box-head">
          <div>
            <h3 className="box-title">Our Servers Mode (Managed Access)</h3>
            <p style={{ margin: '4px 0 0', color: 'var(--text-secondary)', fontSize: 13.5 }}>
              Pick a unique username and submit a request. Once the server admin approves your username, your{' '}
              <span className="code-inline">tun_live_...</span> key activates and saves to{' '}
              <span className="code-inline">~/.tunnel.yaml</span> automatically.
            </p>
          </div>
          <span className="tag tag-yellow">Admin Approval Gate</span>
        </div>

        <form onSubmit={handleRequestAccess}>
          <div className="form-grid">
            <div className="field">
              <label>Unique Username (reserves your subdomain)</label>
              <input
                type="text"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="rahul"
                required
              />
            </div>

            <div className="field">
              <label>Email</label>
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="rahul@dev.io"
                required
              />
            </div>

            <div className="field">
              <label>Managed Server API URL</label>
              <input
                type="text"
                value={managedAdminUrl}
                onChange={(e) => setManagedAdminUrl(e.target.value)}
              />
            </div>

            <div className="field">
              <label>Managed Edge Server Address</label>
              <input
                type="text"
                value={managedServer}
                onChange={(e) => setManagedServer(e.target.value)}
              />
            </div>
          </div>

          <div className="btn-row">
            <button type="submit" className="btn btn-orange" disabled={loading}>
              {loading ? 'Submitting...' : 'Request Access to Our Servers ->'}
            </button>
            <button type="button" className="btn btn-outline" onClick={checkStatus}>
              Check Approval Status
            </button>
          </div>
        </form>

        {error && <div className="notice notice-red">{error}</div>}
      </div>

      {statusData && (
        <div className="box">
          <div className="box-head">
            <h3 className="box-title">Access Request Status</h3>
            {statusData.status === 'APPROVED' && <span className="tag tag-green">APPROVED</span>}
            {statusData.status === 'PENDING' && <span className="tag tag-yellow">PENDING</span>}
            {statusData.status === 'REJECTED' && <span className="tag tag-red">REJECTED</span>}
          </div>

          {statusData.status === 'PENDING' && (
            <div className="notice notice-yellow">
              Username <span className="code-inline">{statusData.username}</span> (ID:{' '}
              <span className="code-inline">{statusData.request_id}</span>) is queued for admin approval. Click{' '}
              <strong>Check Approval Status</strong> after approval.
            </div>
          )}

          {statusData.status === 'REJECTED' && (
            <div className="notice notice-red">
              Denied: {statusData.reason || 'Rejected by admin'}. Your username has been released.
            </div>
          )}

          {statusData.status === 'APPROVED' && (
            <div>
              <div className="notice notice-green" style={{ marginBottom: 12 }}>
                Approved! Token saved to <span className="code-inline">~/.tunnel.yaml</span> (0600 permissions).
              </div>
              <CodeBlock label="Your Managed API Key" code={statusData.token} />
              <CodeBlock
                label="Start tunnel on Our Servers"
                code={`tunnel http 3000 --subdomain ${statusData.username}`}
              />
            </div>
          )}
        </div>
      )}
    </div>
  );
}
