import { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { LuCheck, LuTriangleAlert, LuX } from 'react-icons/lu';

// ---------- Toasts ----------
const ToastCtx = createContext(() => {});
export const useToast = () => useContext(ToastCtx);

export function ToastProvider({ children }) {
  const [items, setItems] = useState([]);
  const push = useCallback((text, bad = false) => {
    const id = Math.random();
    setItems((l) => [...l, { id, text, bad }]);
    setTimeout(() => setItems((l) => l.filter((t) => t.id !== id)), bad ? 8000 : 3500);
  }, []);
  return (
    <ToastCtx.Provider value={push}>
      {children}
      <div className="toasts">
        {items.map((t) => (
          <div key={t.id} className={`toast glass ${t.bad ? 'bad' : ''}`}>
            {t.bad ? <LuTriangleAlert /> : <LuCheck />} {t.text}
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}

// Führt eine Aktion aus und meldet Erfolg oder Fehler.
export function useRun() {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const run = useCallback(async (fn, ok) => {
    setBusy(true);
    try {
      const r = await fn();
      if (ok) toast(ok);
      return r;
    } catch (e) {
      toast(e.message, true);
      throw e;
    } finally {
      setBusy(false);
    }
  }, [toast]);
  return [run, busy];
}

// ---------- Modal ----------
export function Modal({ title, onClose, children, footer, wide = false }) {
  useEffect(() => {
    const onKey = (e) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  return (
    <div className="modal-wrap" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className={`modal glass ${wide ? 'wide' : ''}`} role="dialog" aria-modal="true">
        <div className="modal-head">
          <h2>{title}</h2>
          <button className="icon-btn" onClick={onClose} aria-label="Schließen"><LuX /></button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-foot">{footer}</div>}
      </div>
    </div>
  );
}

// ---------- Formularfelder ----------
export function Field({ label, hint, children }) {
  return (
    <label className="field">
      <span>{label}</span>
      {children}
      {hint && <small className="hint">{hint}</small>}
    </label>
  );
}

export function TextInput({ value, onChange, icon: Icon, ...rest }) {
  return (
    <div className="input">
      {Icon && <Icon />}
      <input value={value ?? ''} onChange={(e) => onChange(e.target.value)} {...rest} />
    </div>
  );
}

export function Select({ value, onChange, options }) {
  return (
    <div className="input select">
      <select value={value ?? ''} onChange={(e) => onChange(e.target.value)}>
        {options.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
      </select>
    </div>
  );
}

export function Toggle({ checked, onChange, label }) {
  return (
    <button type="button" className={`toggle ${checked ? 'on' : ''}`} onClick={() => onChange(!checked)} aria-pressed={checked}>
      <span className="knob" />
      {label && <em>{label}</em>}
    </button>
  );
}

// Zweistufige Bestätigung ohne Browser-Dialog.
export function ConfirmButton({ onConfirm, children, className = 'btn-danger', confirmText = 'Wirklich?', disabled }) {
  const [armed, setArmed] = useState(false);
  useEffect(() => {
    if (!armed) return undefined;
    const t = setTimeout(() => setArmed(false), 4000);
    return () => clearTimeout(t);
  }, [armed]);
  return (
    <button
      type="button"
      className={`${className} ${armed ? 'armed' : ''}`}
      disabled={disabled}
      onClick={() => (armed ? (setArmed(false), onConfirm()) : setArmed(true))}
    >
      {armed ? confirmText : children}
    </button>
  );
}

// Eingabe für eine Menge von Werten (Chips).
export function ChipsInput({ values, onChange, placeholder, suffix }) {
  const [text, setText] = useState('');
  const add = () => {
    const v = text.trim();
    if (v && !values.includes(v)) onChange([...values, v]);
    setText('');
  };
  return (
    <div className="chips-input">
      {values.map((v) => (
        <span key={v} className="chip-x">
          {v}{suffix}
          <button type="button" onClick={() => onChange(values.filter((x) => x !== v))} aria-label="Entfernen"><LuX /></button>
        </span>
      ))}
      <input
        value={text}
        placeholder={placeholder}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ',') { e.preventDefault(); add(); }
          if (e.key === 'Backspace' && !text && values.length) onChange(values.slice(0, -1));
        }}
        onBlur={add}
      />
    </div>
  );
}

export function PageError({ error }) {
  if (!error) return null;
  return <div className="alert"><LuTriangleAlert /> {error}</div>;
}
