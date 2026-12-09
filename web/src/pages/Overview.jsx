import { useCallback, useEffect, useState } from 'react';
import {
  LuArrowDownRight, LuArrowUpRight, LuInbox, LuMailCheck, LuMailX, LuShieldAlert,
  LuSend, LuRefreshCw, LuTriangleAlert, LuActivity, LuShieldCheck, LuBan, LuFingerprint, LuGauge,
} from 'react-icons/lu';
import { api } from '../api.js';
import { AreaChart, BarList, RatioBar, Sparkline } from '../components/charts.jsx';
import { fmtValue, num, trend } from '../format.js';

export const COLORS = {
  received: '#38bdf8',
  spam: '#fbbf24',
  rejected: '#fb7185',
  delivered: '#34d399',
  failed: '#a78bfa',
};

const TRAFFIC_ICONS = {
  received: LuMailCheck,
  spam: LuShieldAlert,
  rejected: LuMailX,
  delivered: LuSend,
  failed: LuTriangleAlert,
};

// Bei Ablehnungen/Spam/Fehlern ist ein Anstieg schlecht.
const BAD_UP = new Set(['spam', 'rejected', 'failed', 'authFailed', 'ipBlocked', 'bans', 'unauthorized', 'rateLimit']);

const RANGES = [
  { key: '24h', label: '24 Std.' },
  { key: '7d', label: '7 Tage' },
  { key: '30d', label: '30 Tage' },
  { key: '90d', label: '90 Tage' },
];

function Trend({ card }) {
  const t = trend(card);
  if (t == null) return <span className="trend muted">neu</span>;
  if (Math.abs(t) < 0.5) return <span className="trend muted">±0 %</span>;
  const up = t > 0;
  const bad = BAD_UP.has(card.key) ? up : !up;
  const Icon = up ? LuArrowUpRight : LuArrowDownRight;
  return (
    <span className={`trend ${bad ? 'bad' : 'good'}`} title="gegenüber den 24 Std. davor">
      <Icon /> {Math.abs(t).toFixed(0)} %
    </span>
  );
}

function TrafficCard({ card, spark }) {
  const Icon = TRAFFIC_ICONS[card.key];
  return (
    <div className="kpi glass" style={{ '--accent': COLORS[card.key] }}>
      <div className="kpi-head">
        <span className="kpi-icon"><Icon /></span>
        <span className="kpi-label">{card.label}</span>
      </div>
      <div className="kpi-row">
        <div className="kpi-value">{num(card.value)}</div>
        <Trend card={card} />
      </div>
      <div className="kpi-sub">{card.key === 'delivered' ? 'ausgehend, ' : ''}letzte 24 Std.</div>
      <Sparkline points={spark} color={COLORS[card.key]} />
    </div>
  );
}

function StatGrid({ cards }) {
  return (
    <div className="stat-grid">
      {cards.map((c) => (
        <div key={c.key} className="stat">
          <span>{c.label}</span>
          <b>{c.present ? fmtValue(c) : '—'}</b>
        </div>
      ))}
    </div>
  );
}

const byKey = (list = []) => Object.fromEntries(list.map((c) => [c.key, c]));

export default function Overview() {
  const [overview, setOverview] = useState(null);
  const [daySeries, setDaySeries] = useState(null);
  const [chart, setChart] = useState(null);
  const [range, setRange] = useState('24h');
  const [hidden, setHidden] = useState(new Set());
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [updated, setUpdated] = useState(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [o, d] = await Promise.all([api('/overview'), api('/timeseries?range=24h')]);
      setOverview(o);
      setDaySeries(d);
      setError('');
      setUpdated(new Date());
    } catch (e) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
    const t = setInterval(load, 30000);
    return () => clearInterval(t);
  }, [load]);

  useEffect(() => {
    if (range === '24h') {
      setChart(daySeries);
      return;
    }
    api(`/timeseries?range=${range}`).then(setChart).catch((e) => setError(e.message));
  }, [range, daySeries]);

  const toggle = (key) => setHidden((h) => {
    const n = new Set(h);
    if (n.has(key)) n.delete(key); else n.add(key);
    return n;
  });

  if (!overview) {
    return error
      ? <div className="alert big"><LuTriangleAlert /> {error}</div>
      : <div className="boot inline"><div className="spinner" /></div>;
  }

  const sparks = Object.fromEntries((daySeries?.series || []).map((s) => [s.key, s.points]));
  const sec = byKey(overview.security);
  const auth = byKey(overview.mailAuth);

  return (
    <div className="page">
      <div className="toolbar">
        <span className="muted">
          {updated ? `Aktualisiert ${updated.toLocaleTimeString('de-DE')}` : ''} · automatisch alle 30 s
        </span>
        <button className="btn-ghost" onClick={load} disabled={loading}>
          <LuRefreshCw className={loading ? 'spin' : ''} /> Aktualisieren
        </button>
      </div>

      {overview.scrapeUp === false && (
        <div className="alert"><LuTriangleAlert /> VictoriaMetrics erreicht den Prometheus-Endpoint von Stalwart nicht. Prüfe Exporter, Zugangsdaten und <code>scrape.yml</code>.</div>
      )}
      {overview.scrapeUp == null && !overview.errors?.length && (
        <div className="alert info"><LuActivity /> Noch keine Metriken eingegangen. Nach dem Aktivieren des Prometheus-Exporters dauert es bis zu einer Minute.</div>
      )}
      {overview.errors?.map((e) => <div key={e} className="alert"><LuTriangleAlert /> {e}</div>)}

      <section className="kpis">
        {overview.traffic.map((c) => <TrafficCard key={c.key} card={c} spark={sparks[c.key]} />)}
      </section>

      <section className="panel glass">
        <div className="panel-head">
          <div>
            <h2>Mailverkehr</h2>
            <p className="muted">Empfangen, Spam, abgewiesen und zugestellt</p>
          </div>
          <div className="segmented small">
            {RANGES.map((r) => (
              <button key={r.key} className={range === r.key ? 'active' : ''} onClick={() => setRange(r.key)}>{r.label}</button>
            ))}
          </div>
        </div>
        <div className="legend">
          {(chart?.series || []).map((s) => (
            <button key={s.key} className={`legend-item ${hidden.has(s.key) ? 'off' : ''}`} onClick={() => toggle(s.key)}>
              <span className="sw" style={{ background: COLORS[s.key] }} />
              {s.label}
              <b>{num(s.points.reduce((a, p) => a + p.v, 0))}</b>
            </button>
          ))}
        </div>
        {chart ? <AreaChart series={chart.series} colors={COLORS} step={chart.step} hidden={hidden} /> : <div className="chart-skeleton" />}
      </section>

      <section className="grid-3">
        <div className="panel glass">
          <div className="panel-head"><h2><LuActivity /> Server live</h2></div>
          <StatGrid cards={overview.live} />
        </div>

        <div className="panel glass">
          <div className="panel-head"><h2><LuShieldCheck /> Sicherheit <small className="muted">24 Std.</small></h2></div>
          <div className="sec-list">
            {[
              ['authFailed', LuFingerprint],
              ['ipBlocked', LuBan],
              ['bans', LuShieldAlert],
              ['unauthorized', LuTriangleAlert],
              ['rateLimit', LuGauge],
              ['authOk', LuShieldCheck],
            ].map(([k, Icon]) => sec[k] && (
              <div key={k} className="sec-row">
                <Icon />
                <span>{sec[k].label}</span>
                <b>{num(sec[k].value)}</b>
                <Trend card={sec[k]} />
              </div>
            ))}
          </div>
        </div>

        <div className="panel glass">
          <div className="panel-head"><h2><LuInbox /> Absender-Prüfung <small className="muted">24 Std.</small></h2></div>
          <RatioBar label="DMARC" pass={auth.dmarcPass?.value ?? 0} fail={auth.dmarcFail?.value ?? 0} />
          <RatioBar label="DKIM" pass={auth.dkimPass?.value ?? 0} fail={auth.dkimFail?.value ?? 0} />
          <RatioBar label="SPF" pass={auth.spfPass?.value ?? 0} fail={auth.spfFail?.value ?? 0} />
        </div>
      </section>

      <section className="panel glass">
        <div className="panel-head">
          <div>
            <h2><LuMailX /> Gründe für Abweisungen</h2>
            <p className="muted">SMTP-Annahme, letzte 24 Std.</p>
          </div>
        </div>
        <BarList items={overview.rejectReasons} color="linear-gradient(90deg, rgba(251,113,133,.35), rgba(251,113,133,.08))" />
      </section>
    </div>
  );
}
