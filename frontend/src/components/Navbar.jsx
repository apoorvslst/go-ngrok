import React, { useState } from 'react';
import { DOC_ITEMS } from '../data/docsContent.jsx';

const WORKBENCH_ITEMS = [
  { id: 'tool:setup', label: 'Tunnel Setup' },
  { id: 'tool:commands', label: 'CLI Builder' },
  { id: 'tool:inspector', label: 'Inspector & Relay' },
  { id: 'tool:admin', label: 'Admin Console' },
];

export default function Navbar({ activeRoute, onNavigate, open, onClose }) {
  const [search, setSearch] = useState('');
  const query = search.trim().toLowerCase();

  const handleSelect = (route) => {
    onNavigate(route);
    if (onClose) onClose();
  };

  const docsList = DOC_ITEMS.filter(
    (item) => !query || item.title.toLowerCase().includes(query)
  );
  const toolsList = WORKBENCH_ITEMS.filter(
    (item) => !query || item.label.toLowerCase().includes(query)
  );

  return (
    <>
      <div className={`sidebar-backdrop ${open ? 'open' : ''}`} onClick={onClose} />
      <aside className={`sidebar ${open ? 'open' : ''}`}>
        <button
          type="button"
          className="sidebar-brand"
          onClick={() => handleSelect('doc:introduction')}
        >
          <span className="brand-mark">G</span>
          <span>GOROK</span>
        </button>

        <input
          type="search"
          className="sidebar-search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Search..."
          aria-label="Search sidebar"
        />

        {docsList.length > 0 && (
          <>
            <div className="sidebar-section-heading">Documentation</div>
            <div className="sidebar-list">
              {docsList.map((item) => {
                const route = `doc:${item.id}`;
                return (
                  <button
                    key={item.id}
                    type="button"
                    className={`nav-link-item ${activeRoute === route ? 'active' : ''}`}
                    onClick={() => handleSelect(route)}
                  >
                    {item.title}
                  </button>
                );
              })}
            </div>
          </>
        )}

        {toolsList.length > 0 && (
          <>
            <div className="sidebar-section-heading">Workbench</div>
            <div className="sidebar-list">
              {toolsList.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  className={`nav-link-item ${activeRoute === item.id ? 'active' : ''}`}
                  onClick={() => handleSelect(item.id)}
                >
                  {item.label}
                </button>
              ))}
            </div>
          </>
        )}
      </aside>
    </>
  );
}
