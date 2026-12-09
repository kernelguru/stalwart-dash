import { useCallback, useEffect, useRef, useState } from 'react';
import {
  LuArrowDownLeft, LuArrowUpRight, LuCog, LuSearch, LuX, LuRefreshCw, LuTriangleAlert, LuCode,
} from 'react-icons/lu';
import { api } from '../api.js';
import { eventLabel, eventTone, evTime, fmtDateTime } from '../events.js';
import { FieldChips } from '../components/EventRow.jsx';
import WebhookSetup from '../components/WebhookSetup.jsx';
import { bytes } from '../format.js';

const RANGES = [['24h', '24 Std.'], ['7d', '7 Tage'], ['30d', '30 Tage'], ['90d', '90 Tage']];
const DIRS = [['', 'Alle'], ['in', 'Eingehend'], ['out', 'Ausgehend'], ['system', 'System']];
const STATUS = [['', 'Alle'], ['delivered', 'Zugestellt'], ['spam', 'Spam'], ['rejected', 'Abgewiesen'], ['failed', 'Unzustellbar'], ['deferred', 'Verzögert'], ['queued', 'Wartend']];

const DIR_ICON = { in: LuArrowDownLeft, out: LuArrowUpRight, system: LuCog };
const DIR_TEXT = { in: 'Eingehend', out: 'Ausgehend', system: 'System' };

const useDebounced = (value, ms) => {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
};

function StatusPill({ mail }) {
  return <span className={`status st-${mail.status}`}>{mail.statusText}</span>;
}

function Detail({ mail, onClose }) {
  const [events, setEvents] = useState(null);
  const [error, setError] = useState('');
  const [raw, setRaw] = useState(false);

  useEffect(() => {
    const p = new URLSearchParams({ t: mail.time });
    if (mail.queueId) p.set('queueId', mail.queueId);
    if (mail.spanId) p.set('spanId', mail.spanId);
    api(`/mails/detail?${p}`).then((r) => setEvents(r.events)).catch((e) => setError(e.message));
  }, [mail]);

  useEffect(() => {
    const onKey = (e) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const DirIcon = DIR_ICON[mail.direction] || LuArrowDownLeft;
  return (
    <>
      <div className="scrim show" onClick={onClose} />
      <aside className="drawer glass">
        <div className="drawer-head">
          <div>
            <span className="muted small"><DirIcon /> {DIR_TEXT[mail.direction]} · {fmtDateTime(new Date(mail.time))}</span>
            <h2>{mail.from || '(kein Absender)'}</h2>
            <div className="muted">an {mail.to || '—'}</div>
          </div>
          <button className="icon-btn" onClick={onClose} aria-label="Schließen"><LuX /></button>
        </div>

        <div className="detail-grid">
          <div><span>Status</span><StatusPill mail={mail} /></div>
          {mail.detail && <div><span>Info</span><b>{mail.detail}</b></div>}
          {mail.remoteIp && <div><span>Absender-IP</span><b>{mail.remoteIp}</b></div>}
          {mail.helo && <div><span>HELO</span><b>{mail.helo}</b></div>}
          {mail.size && <div><span>Größe</span><b>{bytes(Number(mail.size))}</b></div>}
          {mail.queueId && <div><span>Queue-ID</span><b className="mono">{mail.queueId}</b></div>}
        </div>

        <div className="drawer-sub">
          <h3>Ablauf</h3>
          <button className="btn-ghost small" onClick={() => setRaw((r) => !r)}><LuCode /> {raw ? 'Zeitleiste' : 'Rohdaten'}</button>
        </div>
        {error && <div className="alert"><LuTriangleAlert /> {error}</div>}
        {!events && !error && <div className="boot inline small"><div className="spinner" /></div>}
        {events && raw && <pre className="raw">{JSON.stringify(events, null, 2)}</pre>}
        {events && !raw && (
          <ol className="timeline">
            {events.map((ev, i) => (
              <li key={ev.eventId || i} className={`tone-${eventTone(ev.event)}`}>
                <span className="tl-dot" />
                <div className="tl-body">
                  <div className="tl-head">
                    <b>{eventLabel(ev.event)}</b>
                    <time>{evTime(ev).toLocaleTimeString('de-DE')}</time>
                  </div>
                  <FieldChips ev={ev} />
                </div>
              </li>
            ))}
            {events.length === 0 && <li className="muted">Keine Ereignisse gefunden.</li>}
          </ol>
        )}
      </aside>
    </>
  );
}

export default function Mails() {
  const [range, setRange] = useState('24h');
  const [dir, setDir] = useState('');
  const [status, setStatus] = useState('');
  const [text, setText] = useState('');
  const q = useDebounced(text, 350);
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [selected, setSelected] = useState(null);
  const reqId = useRef(0);

  const load = useCallback(async (before) => {
    const id = ++reqId.current;
    setLoading(true);
    const p = new URLSearchParams({ range, direction: dir, status, q, limit: '100' });
    if (before) p.set('before', before);
    try {
      const r = await api(`/mails?${p}`);
      if (id !== reqId.current) return;
      setData((prev) => (before && prev ? { ...r, mails: [...prev.mails, ...r.mails] } : r));
      setError('');
    } catch (e) {
      if (id === reqId.current) setError(e.message);
    } finally {
      if (id === reqId.current) setLoading(false);
    }
  }, [range, dir, status, q]);

  useEffect(() => { load(); }, [load]);

  return (
    <div className="page">
      <WebhookSetup compact />

      <div className="filters glass">
        <div className="input search"><LuSearch /><input value={text} onChange={(e) => setText(e.target.value)} placeholder="Absender, Empfänger, IP, Queue-ID …" /></div>
        <div className="segmented small">{RANGES.map(([k, l]) => <button key={k} className={range === k ? 'active' : ''} onClick={() => setRange(k)}>{l}</button>)}</div>
        <div className="segmented small">{DIRS.map(([k, l]) => <button key={k} className={dir === k ? 'active' : ''} onClick={() => setDir(k)}>{l}</button>)}</div>
        <div className="segmented small wrap">{STATUS.map(([k, l]) => <button key={k} className={status === k ? 'active' : ''} onClick={() => setStatus(k)}>{l}</button>)}</div>
        <button className="icon-btn" onClick={() => load()} title="Aktualisieren"><LuRefreshCw className={loading ? 'spin' : ''} /></button>
      </div>

      {error && <div className="alert"><LuTriangleAlert /> {error}</div>}

      <div className="panel glass table-panel">
        <table className="table">
          <thead>
            <tr><th>Zeit</th><th /><th>Von</th><th>An</th><th>Status</th><th className="hide-sm">Info</th></tr>
          </thead>
          <tbody>
            {data?.mails.map((m) => {
              const Icon = DIR_ICON[m.direction] || LuArrowDownLeft;
              return (
                <tr key={m.id + m.time} onClick={() => setSelected(m)}>
                  <td className="nowrap muted">{fmtDateTime(new Date(m.time))}</td>
                  <td><span className={`dir dir-${m.direction}`} title={DIR_TEXT[m.direction]}><Icon /></span></td>
                  <td className="ellipsis" title={m.from}>{m.from || <span className="muted">—</span>}</td>
                  <td className="ellipsis" title={m.to}>{m.to || <span className="muted">—</span>}</td>
                  <td><StatusPill mail={m} /></td>
                  <td className="ellipsis muted hide-sm" title={m.detail}>{m.detail || m.remoteIp}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
        <div className="mail-cards">
          {data?.mails.map((m) => {
            const Icon = DIR_ICON[m.direction] || LuArrowDownLeft;
            return (
              <button key={m.id + m.time} className="mail-card" onClick={() => setSelected(m)}>
                <div className="mc-top">
                  <span className={`dir dir-${m.direction}`}><Icon /></span>
                  <b className="ellipsis">{m.from || '—'}</b>
                  <StatusPill mail={m} />
                </div>
                <div className="mc-to ellipsis">an {m.to || '—'}</div>
                <div className="mc-foot"><span>{fmtDateTime(new Date(m.time))}</span><span className="ellipsis">{m.detail || m.remoteIp}</span></div>
              </button>
            );
          })}
        </div>
        {data && data.mails.length === 0 && <div className="empty">Keine Mails im gewählten Zeitraum.</div>}
        {!data && !error && <div className="boot inline small"><div className="spinner" /></div>}
        {data?.hasMore && (
          <button className="btn-ghost load-more" disabled={loading} onClick={() => load(data.next)}>Ältere laden</button>
        )}
      </div>

      {selected && <Detail mail={selected} onClose={() => setSelected(null)} />}
    </div>
  );
}
