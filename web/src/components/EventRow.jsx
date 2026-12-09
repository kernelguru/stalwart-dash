import { GROUPS, eventFields, eventLabel, eventTone, evTime, fmtClock, fmtDateTime } from '../events.js';

const GROUP_LABEL = Object.fromEntries(GROUPS.map((g) => [g.key, g.label]));

export function FieldChips({ ev, max = 99, skip = [] }) {
  const fields = eventFields(ev).filter((f) => !skip.includes(f.key)).slice(0, max);
  return (
    <div className="chips">
      {fields.map((f) => (
        <span key={f.key} className="kv" title={`${f.key}: ${f.value}`}>
          <i>{f.label}</i> {f.value}
        </span>
      ))}
    </div>
  );
}

export default function EventRow({ ev, withDate = false, onClick }) {
  const t = evTime(ev);
  const tone = eventTone(ev.event);
  return (
    <div className={`ev-row tone-${tone} ${withDate ? 'with-date' : ''} ${onClick ? 'clickable' : ''}`} onClick={onClick}>
      <time title={t.toLocaleString('de-DE')}>{withDate ? fmtDateTime(t) : fmtClock(t)}</time>
      <span className={`grp grp-${ev.group}`}>{GROUP_LABEL[ev.group] || ev.group}</span>
      <span className="ev-label" title={ev.event}>{eventLabel(ev.event)}</span>
      <FieldChips ev={ev} max={5} skip={['spanId']} />
    </div>
  );
}
