import { useCallback, useEffect, useState } from 'react';
import {
  LuBellRing, LuSend, LuSave, LuCircleCheck, LuTriangleAlert, LuKeyRound, LuLink, LuHistory, LuCircleX,
} from 'react-icons/lu';
import { api } from '../api.js';
import { Field, PageError, TextInput, Toggle, useRun } from '../components/ui.jsx';

const fmt = (t) => new Date(t).toLocaleString('de-DE', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });

export default function Alerts() {
  const [view, setView] = useState(null);
  const [cfg, setCfg] = useState(null);
  const [token, setToken] = useState('');
  const [error, setError] = useState('');
  const [run, busy] = useRun();

  const apply = (v) => {
    setView(v);
    setCfg(v.config);
    setToken('');
  };
  const load = useCallback(() => api('/alerts').then(apply).catch((e) => setError(e.message)), []);
  useEffect(() => {
    load();
    const t = setInterval(() => api('/alerts').then(setView).catch(() => {}), 30000);
    return () => clearInterval(t);
  }, [load]);

  if (!cfg) return error ? <PageError error={error} /> : <div className="boot inline"><div className="spinner" /></div>;

  const setRule = (key, patch) => setCfg((c) => ({ ...c, rules: { ...c.rules, [key]: { ...c.rules[key], ...patch } } }));
  const save = () => run(async () => apply(await api('/alerts', { method: 'PUT', body: { ...cfg, gotifyToken: token } })), 'Alarm-Einstellungen gespeichert');
  const test = () => run(() => api('/alerts/test', { method: 'POST' }), 'Testnachricht an Gotify geschickt');

  const configured = cfg.gotifyUrl && view.tokenSet;

  return (
    <div className="page narrow">
      {view.persistence && <div className="alert"><LuTriangleAlert /> {view.persistence}</div>}

      <section className="panel glass">
        <div className="panel-head">
          <div>
            <h2><LuBellRing /> Gotify</h2>
            <p className="muted">Alarme gehen an deinen Gotify-Server. Aufs iPhone kommen sie mit der App iGotify.</p>
          </div>
          <span className={`badge ${configured ? 'on' : 'off'}`}>{configured ? 'Eingerichtet' : 'Nicht eingerichtet'}</span>
        </div>
        <div className="form-row">
          <Field label="Gotify-URL" hint="Im selben Docker-Netz z. B. http://gotify">
            <TextInput value={cfg.gotifyUrl} onChange={(v) => setCfg({ ...cfg, gotifyUrl: v })} icon={LuLink} placeholder="https://gotify.klemenz.me" />
          </Field>
          <Field label="App-Token" hint={view.tokenSet ? 'Gesetzt – leer lassen, um es zu behalten' : 'In Gotify unter „Apps“ anlegen'}>
            <TextInput type="password" value={token} onChange={setToken} icon={LuKeyRound} placeholder={view.tokenSet ? '••••••••' : 'A…'} autoComplete="off" />
          </Field>
        </div>
        <div className="form-row">
          <Field label="Erinnerung, solange ein Problem besteht" hint="0 = nur beim Auftreten und bei Entwarnung">
            <TextInput value={String(cfg.remindHours)} onChange={(v) => setCfg({ ...cfg, remindHours: parseInt(v, 10) || 0 })} inputMode="numeric" placeholder="Stunden" />
          </Field>
          <Field label="Entwarnung schicken">
            <Toggle checked={cfg.notifyResolve} onChange={(v) => setCfg({ ...cfg, notifyResolve: v })} label={cfg.notifyResolve ? 'Ja' : 'Nein'} />
          </Field>
        </div>
      </section>

      <section className="panel glass">
        <div className="panel-head"><h2><LuTriangleAlert /> Regeln</h2><span className="muted small">geprüft jede Minute</span></div>
        <div className="rules">
          {view.rules.map((r) => {
            const rule = cfg.rules[r.key] || {};
            const st = view.state[r.key];
            return (
              <div key={r.key} className={`rule ${rule.enabled ? '' : 'off'}`}>
                <Toggle checked={!!rule.enabled} onChange={(v) => setRule(r.key, { enabled: v })} />
                <div className="rule-text">
                  <b>{r.label}</b>
                  <small className="muted">{r.hint}</small>
                </div>
                {r.unit && (
                  <div className="rule-thr">
                    <input type="number" min="0" value={rule.threshold ?? 0} onChange={(e) => setRule(r.key, { threshold: Number(e.target.value) })} disabled={!rule.enabled} />
                    <span className="muted small">{r.unit}</span>
                  </div>
                )}
                <div className="rule-state">
                  {!rule.enabled ? <span className="muted small">aus</span>
                    : st?.error ? <span className="status st-deferred" title={st.error}>Messfehler</span>
                      : st?.firing ? <span className="status st-bounced" title={st.detail}>Alarm seit {fmt(st.since)}</span>
                        : r.eventOnly ? <span className="muted small">bei Ereignis</span>
                          : <span className="status st-delivered">OK{r.unit && st ? ` · ${Math.round(st.value)}` : ''}</span>}
                </div>
              </div>
            );
          })}
        </div>
        <div className="row-gap end">
          <button className="btn-ghost" onClick={test} disabled={busy || !configured}><LuSend /> Testnachricht</button>
          <button className="btn-primary" onClick={save} disabled={busy}><LuSave /> Speichern</button>
        </div>
      </section>

      <section className="panel glass">
        <div className="panel-head"><h2><LuHistory /> Letzte Alarme</h2></div>
        {view.history.length === 0 && <div className="empty">Bisher keine Alarme.</div>}
        <div className="hist">
          {view.history.map((h, i) => (
            <div key={i} className="hist-row">
              {h.sent ? <LuCircleCheck className={h.resolved ? 'ok' : 'warn'} /> : <LuCircleX className="bad" />}
              <div className="hist-text">
                <b>{h.title}</b>
                <small className="muted">{h.message}</small>
                {h.error && <small className="bad">Nicht gesendet: {h.error}</small>}
              </div>
              <time className="muted small">{fmt(h.time)}</time>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
