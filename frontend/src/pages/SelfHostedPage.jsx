import React, { useState } from 'react';
import { localAPI } from '../api/client.js';
import CodeBlock from '../components/CodeBlock.jsx';

export default function SelfHostedPage({ localBase, modeState, onRefreshMode }) {
  const [provider, setProvider] = useState('custom-vps');
  const [cloudApiKey, setCloudApiKey] = useState('');
  const [customIp, setCustomIp] = useState('');
  const [customDomain, setCustomDomain] = useState('');
  const [region, setRegion] = useState('blr1');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState(null);

  const handleProvision = async (e) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const data = await localAPI.provisionSelfHosted(
        {
          provider,
          cloud_api_key: cloudApiKey,
          custom_ip: customIp,
          custom_domain: customDomain,
          region,
        },
        localBase
      );
      setResult(data);
      setCloudApiKey('');
      onRefreshMode();
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const activeServer = result ? result.server_addr : modeState.self_hosted_server;
  const activeToken = result ? result.tunnel_token : modeState.self_hosted_token;

  return (
    <div>
      <div className="box">
        <div className="box-head">
          <div>
            <h3 className="box-title">Self-Hosted Mode (Default - Bring Your Own Cloud)</h3>
            <p style={{ margin: '4px 0 0', color: 'var(--text-secondary)', fontSize: 13.5 }}>
              Enter your Cloud API Key (never written to disk) or existing free VM IP. Your dedicated{' '}
              <span className="code-inline">tunneld</span> runs on your own machine and your API key appears right below.
            </p>
          </div>
          <span className="tag tag-orange">Default Mode</span>
        </div>

        <form onSubmit={handleProvision}>
          <div className="form-grid">
            <div className="field">
              <label>Provider</label>
              <select value={provider} onChange={(e) => setProvider(e.target.value)}>
                <option value="digitalocean">DigitalOcean (Cloud API Key)</option>
                <option value="custom-vps">Existing Free VM (Azure Student / Oracle IP)</option>
                <option value="demo">Local Demo (Zero Cost Simulation)</option>
              </select>
            </div>

            {provider !== 'custom-vps' ? (
              <div className="field">
                <label>Cloud API Key (In-memory only)</label>
                <input
                  type="password"
                  value={cloudApiKey}
                  onChange={(e) => setCloudApiKey(e.target.value)}
                  placeholder={provider === 'demo' ? 'Any 6+ char demo key' : 'dop_v1_...'}
                  required
                />
              </div>
            ) : (
              <div className="field">
                <label>VM Public IP</label>
                <input
                  type="text"
                  value={customIp}
                  onChange={(e) => setCustomIp(e.target.value)}
                  placeholder="20.1.2.3"
                  required
                />
              </div>
            )}

            <div className="field">
              <label>Custom Domain (optional - blank uses sslip.io)</label>
              <input
                type="text"
                value={customDomain}
                onChange={(e) => setCustomDomain(e.target.value)}
                placeholder="rahul.dev"
              />
            </div>

            {provider === 'digitalocean' && (
              <div className="field">
                <label>Region</label>
                <input value={region} onChange={(e) => setRegion(e.target.value)} placeholder="blr1" />
              </div>
            )}
          </div>

          <div className="btn-row">
            <button type="submit" className="btn btn-orange" disabled={loading}>
              {loading ? 'Provisioning...' : 'Deploy My Tunnel Server ->'}
            </button>
          </div>
        </form>

        {error && <div className="notice notice-red">{error}</div>}
      </div>

      {activeServer && activeToken && (
        <div className="box">
          <div className="box-head">
            <h3 className="box-title">Your Self-Hosted Server Credentials</h3>
            <span className="tag tag-green">{result ? result.status : 'SAVED IN ~/.tunnel.yaml'}</span>
          </div>

          <div className="table-wrap" style={{ marginBottom: 12 }}>
            <table>
              <tbody>
                <tr>
                  <th style={{ width: 200 }}>Control Server</th>
                  <td><span className="code-inline">{activeServer}</span></td>
                </tr>
                {result?.domain_root && (
                  <tr>
                    <th>Wildcard Root Domain</th>
                    <td><span className="code-inline">*.{result.domain_root}</span></td>
                  </tr>
                )}
                <tr>
                  <th>Your Tunnel API Key</th>
                  <td><span className="code-inline">{activeToken}</span></td>
                </tr>
              </tbody>
            </table>
          </div>

          <CodeBlock
            label="Connect from laptop"
            code={`tunnel http 3000 --server ${activeServer} --subdomain gaurav`}
          />

          {result?.setup_script && (
            <CodeBlock label="VM Bootstrap Script (Cloud-Init)" code={result.setup_script} />
          )}
        </div>
      )}
    </div>
  );
}
