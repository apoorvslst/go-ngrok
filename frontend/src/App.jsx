import React, { useCallback, useEffect, useState } from 'react';
import { DEFAULT_LOCAL_API, DEFAULT_SERVER_API, localAPI } from './api/client.js';
import { DOC_PAGES } from './data/docsContent.jsx';
import Navbar from './components/Navbar.jsx';
import CommandBuilder from './components/CommandBuilder.jsx';
import DocArticlePage from './pages/DocArticlePage.jsx';
import SelfHostedPage from './pages/SelfHostedPage.jsx';
import ManagedPage from './pages/ManagedPage.jsx';
import InspectorPage from './pages/InspectorPage.jsx';
import AdminPage from './pages/AdminPage.jsx';

export default function App() {
  const [theme, setTheme] = useState(() => {
    try {
      return localStorage.getItem('gorok_theme') === 'dark' ? 'dark' : 'light';
    } catch {
      return 'light';
    }
  });
  const [mode, setMode] = useState('self_hosted'); // Client-first default: Self-Hosted (BYOC)
  const [modeState, setModeState] = useState({});
  const [requests, setRequests] = useState([]);
  const [localOnline, setLocalOnline] = useState(false);
  const [activeRoute, setActiveRoute] = useState('doc:introduction');
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [localBase] = useState(DEFAULT_LOCAL_API);
  const [serverBase, setServerBase] = useState(DEFAULT_SERVER_API);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    try {
      localStorage.setItem('gorok_theme', theme);
    } catch {
      // Ignore storage errors in private browsers
    }
  }, [theme]);

  const toggleTheme = () => setTheme((t) => (t === 'light' ? 'dark' : 'light'));

  const refreshMode = useCallback(async () => {
    try {
      const data = await localAPI.getMode(localBase);
      setMode(data.mode || 'self_hosted');
      setModeState(data);
      setLocalOnline(true);
    } catch {
      setLocalOnline(false);
    }
  }, [localBase]);

  const refreshRequests = useCallback(async () => {
    try {
      const data = await localAPI.getRequests(localBase);
      setRequests(Array.isArray(data) ? data : []);
      setLocalOnline(true);
    } catch {
      setLocalOnline(false);
    }
  }, [localBase]);

  useEffect(() => {
    refreshMode();
    refreshRequests();
    const timer = setInterval(refreshRequests, 2500);
    return () => clearInterval(timer);
  }, [refreshMode, refreshRequests]);

  const navigate = (route) => {
    setActiveRoute(route);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  const handleSwitchMode = async (nextMode) => {
    setMode(nextMode);
    setActiveRoute('tool:setup');
    window.scrollTo({ top: 0, behavior: 'smooth' });
    try {
      await localAPI.setMode(nextMode, localBase);
      refreshMode();
    } catch {
      // Allow browsing UI cleanly even if local agent is offline
    }
  };

  const isDocRoute = activeRoute.startsWith('doc:');
  const currentDocId = isDocRoute ? activeRoute.slice(4) : null;
  const currentDoc = currentDocId ? DOC_PAGES[currentDocId] : null;
  const isToolRoute = activeRoute.startsWith('tool:');

  return (
    <div className="app-layout">
      <Navbar
        activeRoute={activeRoute}
        onNavigate={navigate}
        open={sidebarOpen}
        onClose={() => setSidebarOpen(false)}
      />

      <div className="main-column">
        <div className="utility-bar">
          <div className="utility-left">
            <button
              type="button"
              className="util-btn menu-toggle-btn"
              onClick={() => setSidebarOpen((v) => !v)}
            >
              Menu
            </button>
          </div>

          <div className="utility-right">
            <div className="mode-toggle" title="Default: Self-Hosted. Switch right for Our Servers.">
              <button
                type="button"
                className={mode === 'self_hosted' ? 'active' : ''}
                onClick={() => handleSwitchMode('self_hosted')}
              >
                Self-Hosted
              </button>
              <button
                type="button"
                className={mode === 'managed' ? 'active' : ''}
                onClick={() => handleSwitchMode('managed')}
              >
                Our Servers
              </button>
            </div>

            <button type="button" className="util-btn" onClick={toggleTheme}>
              {theme === 'light' ? 'Dark' : 'Light'}
            </button>

            <a
              className="util-btn"
              href="https://github.com/apoorvslst/go-ngrok"
              target="_blank"
              rel="noreferrer"
            >
              GitHub
            </a>
          </div>
        </div>

        <div className="content-wrap">
          <main className={`main-content ${isToolRoute ? 'wide' : ''}`}>
            {isDocRoute && (
              <DocArticlePage docId={currentDocId} onNavigate={navigate} />
            )}

            {activeRoute === 'tool:setup' && (
              <div>
                <div className="page-header">
                  <div>
                    <h1 className="section-heading">
                      {mode === 'managed' ? 'Request Access to Our Servers' : 'Set Up Your Own Server'}
                    </h1>
                    <p className="section-sub">
                      {mode === 'managed'
                        ? 'Pick a unique username and submit an access request. Use the top-right switch anytime to return to Self-Hosted.'
                        : 'Enter your Cloud API key or free Linux VM IP to configure your private tunnel server.'}
                    </p>
                  </div>
                </div>

                {mode === 'self_hosted' ? (
                  <SelfHostedPage
                    localBase={localBase}
                    modeState={modeState}
                    onRefreshMode={refreshMode}
                  />
                ) : (
                  <ManagedPage
                    localBase={localBase}
                    serverBase={serverBase}
                    modeState={modeState}
                    onRefreshMode={refreshMode}
                  />
                )}
              </div>
            )}

            {activeRoute === 'tool:commands' && (
              <CommandBuilder mode={mode} modeState={modeState} />
            )}

            {activeRoute === 'tool:inspector' && (
              <InspectorPage
                localBase={localBase}
                requests={requests}
                localOnline={localOnline}
                onRefresh={refreshRequests}
              />
            )}

            {activeRoute === 'tool:admin' && (
              <AdminPage serverBase={serverBase} onServerBaseChange={setServerBase} />
            )}
          </main>

          {currentDoc && (
            <aside className="toc-rail" aria-label="On this page">
              <div className="toc-title">On This Page</div>
              <ul className="toc-list">
                {currentDoc.sections.map((sec) => (
                  <li key={sec.id}>
                    <a className="toc-link" href={`#${sec.id}`}>
                      {sec.heading}
                    </a>
                  </li>
                ))}
              </ul>
            </aside>
          )}
        </div>
      </div>
    </div>
  );
}
