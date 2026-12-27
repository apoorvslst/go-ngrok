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
      return localStorage.getItem('gorok_theme') || 'light';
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
    <div>
      <header className="top-header">
        <div className="header-left">
          <button
            type="button"
            className="header-util-btn menu-toggle-btn"
            onClick={() => setSidebarOpen((v) => !v)}
          >
            Menu
          </button>

          <button type="button" className="brand-btn" onClick={() => navigate('doc:introduction')}>
            <span className="brand-mark">G</span>
            <span>GOROK</span>
          </button>

          <nav className="header-nav" aria-label="Main navigation">
            <button
              type="button"
              className={`header-nav-btn ${activeRoute === 'doc:introduction' ? 'active' : ''}`}
              onClick={() => navigate('doc:introduction')}
            >
              Docs
            </button>
            <button
              type="button"
              className={`header-nav-btn ${activeRoute === 'doc:how-to-use' ? 'active' : ''}`}
              onClick={() => navigate('doc:how-to-use')}
            >
              How to Use
            </button>
            <button
              type="button"
              className={`header-nav-btn ${activeRoute === 'doc:architecture' ? 'active' : ''}`}
              onClick={() => navigate('doc:architecture')}
            >
              Architecture
            </button>
            <button
              type="button"
              className={`header-nav-btn ${activeRoute === 'tool:setup' ? 'active' : ''}`}
              onClick={() => navigate('tool:setup')}
            >
              Setup
            </button>
            <button
              type="button"
              className={`header-nav-btn ${activeRoute === 'tool:inspector' ? 'active' : ''}`}
              onClick={() => navigate('tool:inspector')}
            >
              Inspector
            </button>
          </nav>
        </div>

        <div className="header-right">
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

          <button type="button" className="header-util-btn" onClick={toggleTheme}>
            {theme === 'light' ? 'Dark' : 'Light'}
          </button>

          <a
            className="header-util-btn"
            href="https://github.com/apoorvslst/go-ngrok"
            target="_blank"
            rel="noreferrer"
          >
            GitHub
          </a>
        </div>
      </header>

      <div className="docs-shell">
        <Navbar
          activeRoute={activeRoute}
          onNavigate={navigate}
          localOnline={localOnline}
          requestCount={requests.length}
          open={sidebarOpen}
          onClose={() => setSidebarOpen(false)}
        />

        <div className="content-wrap">
          <main className={`main-content ${isToolRoute ? 'wide' : ''}`}>
            {isDocRoute && (
              <DocArticlePage docId={currentDocId} onNavigate={navigate} />
            )}

            {activeRoute === 'tool:setup' && (
              <div>
                <div className="page-header">
                  <div>
                    <div className="section-kicker">
                      {mode === 'managed' ? 'Our Servers Mode' : 'Self-Hosted Mode (Default)'}
                    </div>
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
              <hr className="toc-divider" />
              <div className="toc-title">Tools</div>
              <button type="button" className="toc-action" onClick={() => navigate('tool:setup')}>
                Tunnel Setup
              </button>
              <button type="button" className="toc-action" onClick={() => navigate('tool:commands')}>
                CLI Builder
              </button>
              <button type="button" className="toc-action" onClick={() => navigate('tool:inspector')}>
                Inspector &amp; Relay
              </button>
              <button type="button" className="toc-action" onClick={toggleTheme}>
                Switch to {theme === 'light' ? 'Dark' : 'Light'} Mode
              </button>
            </aside>
          )}
        </div>
      </div>
    </div>
  );
}
