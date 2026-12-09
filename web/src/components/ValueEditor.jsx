import { useState } from 'react';
import { LuChevronDown, LuChevronRight, LuPlus, LuX } from 'react-icons/lu';
import { bytes } from '../format.js';
import { Toggle } from './ui.jsx';

// Allgemeiner Editor für beliebige Stalwart-Objekte. Er leitet die Eingabeart aus
// den tatsächlichen Werten ab, damit er mit jeder Server-Version funktioniert.

const DURATION = /(timeout|duration|after|interval|heartbeat|ttl|expir|delay|wait|period|throttle|retry)/i;
const SIZE = /(size|bytes|quota|memory|buffer)/i;

const human = (key, n) => {
  if (typeof n !== 'number') return null;
  if (DURATION.test(key) && n >= 1000) {
    const s = n / 1000;
    if (s < 120) return `${s} s`;
    if (s < 7200) return `${+(s / 60).toFixed(1)} Min.`;
    if (s < 172800) return `${+(s / 3600).toFixed(1)} Std.`;
    return `${+(s / 86400).toFixed(1)} Tage`;
  }
  if (SIZE.test(key) && n >= 1024) return bytes(n);
  return null;
};

const isSet = (v) => v && typeof v === 'object' && !Array.isArray(v) && Object.keys(v).length > 0
  && Object.values(v).every((x) => x === true);

const label = (k) => k.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/^./, (c) => c.toUpperCase());

function Scalar({ k, value, onChange }) {
  if (typeof value === 'boolean') return <Toggle checked={value} onChange={onChange} label={value ? 'Ja' : 'Nein'} />;
  if (typeof value === 'number') {
    const h = human(k, value);
    return (
      <div className="ve-num">
        <input type="number" value={value} onChange={(e) => onChange(e.target.value === '' ? 0 : Number(e.target.value))} />
        {h && <span className="muted small">= {h}</span>}
      </div>
    );
  }
  const str = value ?? '';
  if (String(str).includes('\n') || String(str).length > 80) {
    return <textarea className="ve-text" rows={Math.min(12, String(str).split('\n').length + 1)} value={str} onChange={(e) => onChange(e.target.value)} />;
  }
  return (
    <input
      className="ve-input"
      value={str}
      placeholder={value === null ? '(leer)' : ''}
      onChange={(e) => onChange(e.target.value === '' && value === null ? null : e.target.value)}
    />
  );
}

function SetEditor({ value, onChange }) {
  const [text, setText] = useState('');
  const keys = Object.keys(value || {});
  const add = () => {
    if (text.trim()) onChange({ ...(value || {}), [text.trim()]: true });
    setText('');
  };
  return (
    <div className="chips-input">
      {keys.map((k) => (
        <span key={k} className="chip-x">{k}
          <button type="button" onClick={() => { const n = { ...value }; delete n[k]; onChange(n); }}><LuX /></button>
        </span>
      ))}
      <input value={text} onChange={(e) => setText(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && (e.preventDefault(), add())} onBlur={add} placeholder="hinzufügen …" />
    </div>
  );
}

function ObjectEditor({ value, onChange, depth }) {
  const [open, setOpen] = useState(depth < 1);
  const [newKey, setNewKey] = useState('');
  const keys = Object.keys(value).filter((k) => k !== '@type');
  const variant = value['@type'];
  return (
    <div className={`ve-obj depth-${Math.min(depth, 3)}`}>
      <button type="button" className="ve-toggle" onClick={() => setOpen((o) => !o)}>
        {open ? <LuChevronDown /> : <LuChevronRight />}
        {variant ? <span className="badge">{variant}</span> : null}
        <span className="muted small">{keys.length} Feld(er)</span>
      </button>
      {open && (
        <div className="ve-fields">
          {variant !== undefined && (
            <div className="ve-row">
              <span className="ve-key">Variante (@type)</span>
              <input className="ve-input" value={variant} onChange={(e) => onChange({ ...value, '@type': e.target.value })} />
            </div>
          )}
          {keys.map((k) => (
            <div key={k} className="ve-row">
              <span className="ve-key" title={k}>{/^\d+$/.test(k) ? `#${Number(k) + 1}` : label(k)}</span>
              <ValueEditor k={k} value={value[k]} depth={depth + 1} onChange={(v) => onChange({ ...value, [k]: v })} />
              <button type="button" className="icon-btn ve-del" title="Feld entfernen" onClick={() => { const n = { ...value }; delete n[k]; onChange(n); }}><LuX /></button>
            </div>
          ))}
          <div className="ve-add">
            <input className="ve-input" value={newKey} onChange={(e) => setNewKey(e.target.value)} placeholder="neuer Schlüssel" />
            <button type="button" className="btn-ghost small" onClick={() => { if (newKey) onChange({ ...value, [newKey]: '' }); setNewKey(''); }}><LuPlus /> Feld</button>
          </div>
        </div>
      )}
    </div>
  );
}

export default function ValueEditor({ k = '', value, onChange, depth = 0 }) {
  if (Array.isArray(value)) {
    return <textarea className="ve-text mono" rows={4} value={JSON.stringify(value, null, 2)} onChange={(e) => { try { onChange(JSON.parse(e.target.value)); } catch { /* weiter tippen */ } }} />;
  }
  if (isSet(value)) return <SetEditor value={value} onChange={onChange} />;
  if (value && typeof value === 'object') return <ObjectEditor value={value} onChange={onChange} depth={depth} />;
  return <Scalar k={k} value={value} onChange={onChange} />;
}

export { label as fieldLabel };
