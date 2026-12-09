import { useEffect, useState } from 'react';
import { LuWebhook, LuCheck, LuTriangleAlert, LuZap } from 'react-icons/lu';
import { api } from '../api.js';

// Zeigt den Zustand des Stalwart-Webhooks und richtet ihn auf Knopfdruck ein.
export default function WebhookSetup({ compact = false }) {
  const [state, setState] = useState(null);
  const [url, setUrl] = useState(`${window.location.origin}/webhook/stalwart`);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState(null);

  const load = () => api('/webhook').then(setState).catch((e) => setMsg({ bad: true, text: e.message }));
  useEffect(() => { load(); }, []);

  const setup = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const r = await api('/webhook/setup', { method: 'POST', body: { url } });
      setMsg({ text: r.updated ? 'Webhook in Stalwart aktualisiert.' : 'Webhook in Stalwart angelegt. Die ersten Ereignisse kommen innerhalb weniger Sekunden.' });
      load();
    } catch (e) {
      setMsg({ bad: true, text: e.message });
    } finally {
      setBusy(false);
    }
  };

  const hook = state?.hooks?.find((h) => h.url === url);
  const received = state?.stats?.received ?? 0;
  const lastAt = state?.stats?.lastAt && !state.stats.lastAt.startsWith('0001') ? new Date(state.stats.lastAt) : null;

  if (compact && received > 0) return null;

  return (
    <div className="panel glass setup">
      <div className="panel-head">
        <div>
          <h2><LuWebhook /> Ereignisse von Stalwart</h2>
          <p className="muted">
            Mail-Verlauf, Live-Logs und Sicherheitsdaten kommen über einen Telemetrie-Webhook. Stalwart schickt die Ereignisse
            signiert an das Dashboard, gespeichert werden sie 90 Tage.
          </p>
        </div>
      </div>

      <div className="setup-status">
        <div className={`chip ${state?.stats?.secretConfigured ? 'ok' : 'bad'}`}>
          {state?.stats?.secretConfigured ? <LuCheck /> : <LuTriangleAlert />} WEBHOOK_SECRET {state?.stats?.secretConfigured ? 'gesetzt' : 'fehlt in der .env'}
        </div>
        <div className={`chip ${hook ? 'ok' : ''}`}>
          {hook ? <LuCheck /> : <LuZap />} {hook ? `In Stalwart eingerichtet${hook.enable === false ? ' (deaktiviert)' : ''}` : 'Noch nicht in Stalwart eingerichtet'}
        </div>
        <div className={`chip ${received ? 'ok' : ''}`}>
          {received ? <LuCheck /> : <LuZap />} {received ? `${received} Ereignisse empfangen${lastAt ? `, zuletzt ${lastAt.toLocaleTimeString('de-DE')}` : ''}` : 'Seit dem Start nichts empfangen'}
        </div>
      </div>
      {state?.stalwartError && <div className="alert"><LuTriangleAlert /> Webhooks in Stalwart nicht lesbar: {state.stalwartError}</div>}
      {state?.stats?.lastError && <div className="alert"><LuTriangleAlert /> Letzter Fehler beim Speichern: {state.stats.lastError}</div>}

      <label className="field">
        <span>Adresse, unter der Stalwart das Dashboard erreicht</span>
        <div className="input"><LuWebhook /><input value={url} onChange={(e) => setUrl(e.target.value)} /></div>
        <small className="hint">Laufen beide im selben Docker-Netz, geht auch <code>http://stalwart-dash:8080/webhook/stalwart</code>.</small>
      </label>

      {msg && <div className={`alert ${msg.bad ? '' : 'info'}`}>{msg.bad ? <LuTriangleAlert /> : <LuCheck />} {msg.text}</div>}

      <div className="setup-actions">
        <button className="btn-primary" onClick={setup} disabled={busy || !state?.stats?.secretConfigured}>
          {busy ? <span className="spinner sm" /> : <LuZap />} {hook ? 'Webhook aktualisieren' : 'In Stalwart einrichten'}
        </button>
        <span className="muted small">Abonniert {state?.events?.length ?? '…'} Ereignistypen (Level debug, nur diese Liste).</span>
      </div>
    </div>
  );
}
