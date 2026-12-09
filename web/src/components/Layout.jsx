import { useEffect, useState } from 'react';
import { LuLogOut, LuMenu, LuX } from 'react-icons/lu';
import { api } from '../api.js';
import { ROUTES } from '../routes.js';

function StatusDot({ label, state }) {
  const cls = state == null ? 'dot' : state.ok ? 'dot ok' : 'dot bad';
  return (
    <div className="status-row" title={state?.error || ''}>
      <span className={cls} /> {label}
    </div>
  );
}

export default function Layout({ me, route, navigate, onLogout, children }) {
  const [status, setStatus] = useState(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    let alive = true;
    const load = () => api('/status').then((s) => alive && setStatus(s)).catch(() => {});
    load();
    const t = setInterval(load, 30000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  const go = (path) => {
    navigate(path);
    setOpen(false);
  };

  return (
    <div className="shell">
      <div className="bg-orbs" aria-hidden="true"><span /><span /><span /></div>
      <aside className={`sidebar glass ${open ? 'open' : ''}`}>
        <div className="brand">
          <img src="/favicon.svg" alt="" />
          <div>
            <strong>Stalwart Dash</strong>
            <small>{me.stalwartUrl?.replace(/^https?:\/\//, '')}</small>
          </div>
          <button className="icon-btn only-mobile" onClick={() => setOpen(false)} aria-label="Menü schließen"><LuX /></button>
        </div>
        <nav>
          {ROUTES.map((r) => {
            const Icon = r.icon;
            return (
              <a
                key={r.path}
                href={r.path}
                className={`nav-item ${r.path === route.path ? 'active' : ''}`}
                onClick={(e) => {
                  e.preventDefault();
                  go(r.path);
                }}
              >
                <Icon />
                <span>{r.label}</span>
                {r.milestone && <em>M{r.milestone}</em>}
              </a>
            );
          })}
        </nav>
        <div className="sidebar-foot">
          <StatusDot label="Stalwart" state={status?.stalwart} />
          <StatusDot label="Metriken" state={status?.victoriametrics} />
          <StatusDot label="Ereignisse" state={status?.victorialogs?.ok === false ? status.victorialogs : (status?.webhook?.received > 0 ? { ok: true } : null)} />
          <div className="user">
            <div className="avatar">{(me.user || '?').slice(0, 1).toUpperCase()}</div>
            <div className="user-meta">
              <strong>{me.user}</strong>
              <small>{me.edition ? `Stalwart ${me.edition}` : 'Administrator'}{me.version && me.version !== 'dev' ? ` · ${me.version}` : ''}</small>
            </div>
            <button className="icon-btn" onClick={onLogout} title="Abmelden" aria-label="Abmelden"><LuLogOut /></button>
          </div>
        </div>
      </aside>
      {open && <div className="scrim" onClick={() => setOpen(false)} />}
      <main className="main">
        <header className="topbar">
          <button className="icon-btn only-mobile" onClick={() => setOpen(true)} aria-label="Menü öffnen"><LuMenu /></button>
          <h1>{route.label}</h1>
          <div id="topbar-actions" className="topbar-actions" />
        </header>
        {children}
      </main>
    </div>
  );
}
