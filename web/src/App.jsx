import { useCallback, useEffect, useState } from 'react';
import { api, onUnauthorized } from './api.js';
import Login from './pages/Login.jsx';
import Layout from './components/Layout.jsx';
import Overview from './pages/Overview.jsx';
import Placeholder from './pages/Placeholder.jsx';
import Mails from './pages/Mails.jsx';
import Logs from './pages/Logs.jsx';
import Security from './pages/Security.jsx';
import Accounts from './pages/Accounts.jsx';
import Domains from './pages/Domains.jsx';
import Queue from './pages/Queue.jsx';
import Exchange from './pages/Exchange.jsx';
import Settings from './pages/Settings.jsx';
import Alerts from './pages/Alerts.jsx';
import { ToastProvider } from './components/ui.jsx';

const PAGES = {
  '/': Overview, '/mails': Mails, '/logs': Logs, '/security': Security,
  '/alerts': Alerts, '/queue': Queue, '/accounts': Accounts, '/domains': Domains, '/exchange': Exchange, '/settings': Settings,
};
import { ROUTES } from './routes.js';

const usePath = () => {
  const [path, setPath] = useState(window.location.pathname);
  useEffect(() => {
    const onPop = () => setPath(window.location.pathname);
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);
  const navigate = useCallback((to) => {
    if (to !== window.location.pathname) window.history.pushState({}, '', to);
    setPath(to);
  }, []);
  return [path, navigate];
};

export default function App() {
  const [me, setMe] = useState(undefined); // undefined = lädt, null = abgemeldet
  const [path, navigate] = usePath();

  useEffect(() => {
    api('/auth/me').then(setMe).catch(() => setMe(null));
    return onUnauthorized(() => setMe(null));
  }, []);

  const logout = async () => {
    try {
      await api('/auth/logout', { method: 'POST' });
    } finally {
      setMe(null);
    }
  };

  if (me === undefined) {
    return <div className="boot"><div className="spinner" /></div>;
  }
  if (me === null) {
    return <Login onLogin={() => api('/auth/me').then(setMe)} />;
  }

  const route = ROUTES.find((r) => r.path === path) || ROUTES[0];
  return (
    <ToastProvider>
    <Layout me={me} route={route} navigate={navigate} onLogout={logout}>
      {PAGES[route.path] ? (() => { const P = PAGES[route.path]; return <P key={route.path} />; })() : <Placeholder route={route} />}
    </Layout>
    </ToastProvider>
  );
}
