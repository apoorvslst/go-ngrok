// Clean API client aligned 100% with Go-Ngrok backend endpoints:
// - Local Client Daemon (:4040): /api/mode, /api/requests, /api/replay, /api/relay-webhook, /api/self-hosted/provision, /api/managed/*
// - Server Control/Admin (:9090): /healthz, /readyz, /metrics, /api/public/access-request, /api/admin/*

export const DEFAULT_LOCAL_API = 'http://localhost:4040';
export const DEFAULT_SERVER_API = 'http://localhost:9090';

async function requestJSON(url, options = {}) {
  const res = await fetch(url, {
    ...options,
    headers: {
      'Content-Type': 'application/json',
      ...(options.headers || {}),
    },
  });
  const text = await res.text();
  let data = {};
  try {
    data = text ? JSON.parse(text) : {};
  } catch {
    data = { error: text };
  }
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

// --- Local Client (:4040) APIs ---
export const localAPI = {
  getMode: (base = DEFAULT_LOCAL_API) => requestJSON(`${base}/api/mode`),
  setMode: (mode, base = DEFAULT_LOCAL_API) =>
    requestJSON(`${base}/api/mode`, { method: 'POST', body: JSON.stringify({ mode }) }),
  getRequests: (base = DEFAULT_LOCAL_API) => requestJSON(`${base}/api/requests`),
  replayRequest: (id, base = DEFAULT_LOCAL_API) =>
    requestJSON(`${base}/api/replay?id=${encodeURIComponent(id)}`, { method: 'POST' }),
  relayWebhook: (payload, base = DEFAULT_LOCAL_API) =>
    requestJSON(`${base}/api/relay-webhook`, { method: 'POST', body: JSON.stringify(payload) }),
  provisionSelfHosted: (payload, base = DEFAULT_LOCAL_API) =>
    requestJSON(`${base}/api/self-hosted/provision`, { method: 'POST', body: JSON.stringify(payload) }),
  requestManagedAccess: (payload, base = DEFAULT_LOCAL_API) =>
    requestJSON(`${base}/api/managed/request-access`, { method: 'POST', body: JSON.stringify(payload) }),
  getManagedStatus: (base = DEFAULT_LOCAL_API) => requestJSON(`${base}/api/managed/status`),
};

// --- Server Admin (:9090) APIs ---
export const adminAPI = {
  getHealth: (serverBase) => requestJSON(`${serverBase}/healthz`),
  getReady: (serverBase) => requestJSON(`${serverBase}/readyz`),
  getMetricsText: async (serverBase) => {
    const res = await fetch(`${serverBase}/metrics`);
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    return res.text();
  },
  getStatus: (serverBase, adminToken) =>
    requestJSON(`${serverBase}/api/admin/status`, {
      headers: { Authorization: `Bearer ${adminToken}` },
    }),
  getTunnels: (serverBase, adminToken) =>
    requestJSON(`${serverBase}/api/admin/tunnels`, {
      headers: { Authorization: `Bearer ${adminToken}` },
    }),
  getTokens: (serverBase, adminToken) =>
    requestJSON(`${serverBase}/api/admin/tokens`, {
      headers: { Authorization: `Bearer ${adminToken}` },
    }),
  createToken: (serverBase, adminToken, email) =>
    requestJSON(`${serverBase}/api/admin/tokens`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${adminToken}` },
      body: JSON.stringify({ email }),
    }),
  revokeToken: (serverBase, adminToken, id) =>
    requestJSON(`${serverBase}/api/admin/tokens/${id}`, {
      method: 'DELETE',
      headers: { Authorization: `Bearer ${adminToken}` },
    }),
  getAccessRequests: (serverBase, adminToken) =>
    requestJSON(`${serverBase}/api/admin/access-requests`, {
      headers: { Authorization: `Bearer ${adminToken}` },
    }),
  approveAccessRequest: (serverBase, adminToken, id) =>
    requestJSON(`${serverBase}/api/admin/access-requests/${id}/approve`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${adminToken}` },
    }),
  rejectAccessRequest: (serverBase, adminToken, id, reason = 'Denied by admin') =>
    requestJSON(`${serverBase}/api/admin/access-requests/${id}/reject`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${adminToken}` },
      body: JSON.stringify({ reason }),
    }),
};
