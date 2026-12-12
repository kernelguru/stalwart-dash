import { useEffect, useMemo, useRef, useState } from 'react';
import { LuPause, LuPlay, LuSearch, LuTriangleAlert, LuX } from 'react-icons/lu';
import { api } from '../api.js';
import { GROUPS } from '../events.js';
import EventRow, { FieldChips } from '../components/EventRow.jsx';
import WebhookSetup from '../components/WebhookSetup.jsx';
import { eventLabel } from '../events.js';

const RANGES = [['live', 'Live'], ['1h', '1 Std.'], ['24h', '24 Std.'], ['7d', '7 Tage'], ['30d', '30 Tage'], ['90d', '90 Tage']];
const MAX_LIVE = 1000;

export default function Logs() {
  const [mode, setMode] = useState('live');
  const [paused, setPaused] = useState(false);
  const [groups, setGroups] = useState(new Set());
  const [text, setText] = useState('');
  const [events, setEvents] = useState([]);
  const [error, setError] = useState('');
  const [open, setOpen] = useState(null);
  const [challenges, setChallenges] = useState(false);
  const seq = useRef(0);
  const pausedRef = useRef(false);
  pausedRef.current = paused;

  // Live: Ringpuffer im Backend alle 2 s abfragen.
  useEffect(() => {
    if (mode !== 'live') return undefined;
    seq.current = 0;
    setEvents([]);
    let alive = true;
    const tick = async () => {
      if (pausedRef.current) return;
      try {
        const r = await api(`/events/live?since=${seq.current}${challenges ? '&challenges=1' : ''}`);
        if (!alive) return;
        seq.current = r.seq;
        if (r.events.length) {
          setEvents((prev) => [...r.events.slice().reverse(), ...prev].slice(0, MAX_LIVE));
        }
        setError('');
      } catch (e) {
        if (alive) setError(e.message);
      }
    };
    tick();
    const t = setInterval(tick, 2000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [mode, challenges]);

  // Verlauf: Suche in VictoriaLogs.
  useEffect(() => {
    if (mode === 'live') return undefined;
    const p = new URLSearchParams({ range: mode, q: text, groups: [...groups].join(','), limit: '500' });
    if (challenges) p.set('challenges', '1');
    const t = setTimeout(() => {
      api(`/events?${p}`).then((r) => { setEvents(r.events); setError(''); }).catch((e) => setError(e.message));
    }, 300);
    return () => clearTimeout(t);
  }, [mode, text, groups, challenges]);

  // Im Live-Modus wird lokal gefiltert.
  const shown = useMemo(() => {
    if (mode !== 'live') return events;
    const needle = text.trim().toLowerCase();
    return events.filter((e) => (groups.size === 0 || groups.has(e.group))
      && (!needle || (e._msg || '').toLowerCase().includes(needle) || eventLabel(e.event).toLowerCase().includes(needle)));
  }, [events, groups, text, mode]);

  const toggleGroup = (g) => setGroups((s) => {
    const n = new Set(s);
    if (n.has(g)) n.delete(g); else n.add(g);
    return n;
  });

  return (
    <div className="page">
      <WebhookSetup compact />
      <div className="filters glass">
        <div className="input search"><LuSearch /><input value={text} onChange={(e) => setText(e.target.value)} placeholder="Volltextsuche …" /></div>
        <div className="segmented small wrap">{RANGES.map(([k, l]) => <button key={k} className={mode === k ? 'active' : ''} onClick={() => setMode(k)}>{l}</button>)}</div>
        {mode === 'live' && (
          <button className={`btn-ghost ${paused ? '' : 'live'}`} onClick={() => setPaused((p) => !p)}>
            {paused ? <><LuPlay /> Fortsetzen</> : <><span className="pulse" /> <LuPause /> Pausieren</>}
          </button>
        )}
      </div>
      <div className="group-chips">
        {GROUPS.map((g) => (
          <button key={g.key} className={`grp-chip grp-${g.key} ${groups.has(g.key) ? 'on' : ''}`} onClick={() => toggleGroup(g.key)}>{g.label}</button>
        ))}
        <button
          className={`grp-chip ${challenges ? 'on' : ''}`}
          title="Erste Anfrage eines Clients ohne Zugangsdaten (401), danach folgt der eigentliche Login. Kein Angriff."
          onClick={() => setChallenges((c) => !c)}
        >Login-Anforderungen</button>
        {groups.size > 0 && <button className="btn-ghost small" onClick={() => setGroups(new Set())}><LuX /> Filter zurücksetzen</button>}
      </div>
      {error && <div className="alert"><LuTriangleAlert /> {error}</div>}

      <div className="panel glass log-panel">
        {shown.map((ev, i) => (
          <div key={(ev.eventId || '') + ev._time + i}>
            <EventRow ev={ev} withDate={mode !== 'live' && mode !== '1h'} onClick={() => setOpen(open === i ? null : i)} />
            {open === i && <div className="ev-detail"><FieldChips ev={ev} /><code>{ev.event}</code></div>}
          </div>
        ))}
        {shown.length === 0 && <div className="empty">{mode === 'live' ? 'Warte auf Ereignisse …' : 'Keine Ereignisse gefunden.'}</div>}
      </div>
    </div>
  );
}
