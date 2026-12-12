import { useEffect, useState } from 'react';
import { LuBan, LuGlobe, LuShieldAlert, LuTriangleAlert, LuUserX, LuFingerprint } from 'react-icons/lu';
import { api } from '../api.js';
import { BarList } from '../components/charts.jsx';
import EventRow from '../components/EventRow.jsx';
import WebhookSetup from '../components/WebhookSetup.jsx';
import { num } from '../format.js';

const RANGES = [['24h', '24 Std.'], ['7d', '7 Tage'], ['30d', '30 Tage'], ['90d', '90 Tage']];

const toItems = (list) => list.map((c) => ({ key: c.key, label: c.proxy ? `${c.key} (über ${c.proxy})` : c.key, value: c.count }));

export default function Security() {
  const [range, setRange] = useState('24h');
  const [data, setData] = useState(null);
  const [overview, setOverview] = useState(null);
  const [error, setError] = useState('');

  useEffect(() => {
    setData(null);
    api(`/security?range=${range}`).then(setData).catch((e) => setError(e.message));
  }, [range]);
  useEffect(() => { api('/overview').then(setOverview).catch(() => {}); }, []);

  return (
    <div className="page">
      <WebhookSetup compact />
      <div className="toolbar">
        <span className="muted">Auswertung der Stalwart-Ereignisse</span>
        <div className="segmented small">{RANGES.map(([k, l]) => <button key={k} className={range === k ? 'active' : ''} onClick={() => setRange(k)}>{l}</button>)}</div>
      </div>
      {error && <div className="alert"><LuTriangleAlert /> {error}</div>}
      {data?.errors?.map((e) => <div key={e} className="alert"><LuTriangleAlert /> {e}</div>)}

      {overview && (
        <section className="sec-cards">
          {overview.security.map((c) => (
            <div key={c.key} className="stat glass">
              <span>{c.label} <small className="muted">24 Std.</small></span>
              <b>{num(c.value)}</b>
            </div>
          ))}
        </section>
      )}

      <section className="grid-3">
        <div className="panel glass">
          <div className="panel-head"><h2><LuFingerprint /> Auffällige IPs</h2></div>
          {data ? (data.topIps.length ? <BarList items={toItems(data.topIps)} color="linear-gradient(90deg, rgba(251,113,133,.35), rgba(251,113,133,.06))" single /> : <div className="empty">Keine Auffälligkeiten</div>) : <div className="chart-skeleton sm" />}
        </div>
        <div className="panel glass">
          <div className="panel-head"><h2><LuUserX /> Fehlgeschlagene Logins nach Konto</h2></div>
          {data ? (data.topAccounts.length ? <BarList items={toItems(data.topAccounts)} color="linear-gradient(90deg, rgba(251,191,36,.3), rgba(251,191,36,.06))" single /> : <div className="empty">Keine fehlgeschlagenen Logins</div>) : <div className="chart-skeleton sm" />}
        </div>
        <div className="panel glass">
          <div className="panel-head"><h2><LuGlobe /> Absender-Domains mit SPF/DKIM/DMARC-Fehlern</h2></div>
          {data ? (data.failedDomains.length ? <BarList items={toItems(data.failedDomains)} color="linear-gradient(90deg, rgba(167,139,250,.3), rgba(167,139,250,.06))" single /> : <div className="empty">Keine Fehler</div>) : <div className="chart-skeleton sm" />}
        </div>
      </section>

      <section className="panel glass log-panel">
        <div className="panel-head"><h2><LuBan /> Sperren und abgewiesene Zugriffe</h2></div>
        {data?.bans.map((ev, i) => <EventRow key={(ev.eventId || '') + i} ev={ev} withDate />)}
        {data && data.bans.length === 0 && <div className="empty"><LuShieldAlert /> Keine Sperren im Zeitraum.</div>}
      </section>
    </div>
  );
}
