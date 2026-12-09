import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  LuRotateCw, LuSearch, LuSave, LuCode, LuListTree, LuTrash2, LuPlus, LuUndo2, LuTriangleAlert,
} from 'react-icons/lu';
import * as J from '../jmap.js';
import ValueEditor, { fieldLabel } from '../components/ValueEditor.jsx';
import { ConfirmButton, PageError, useRun } from '../components/ui.jsx';

// Objekte aus https://stalw.art/docs/ref/ (Stalwart 1.2), ohne Enterprise-Objekte.
const GROUPS = [
  ['Netzwerk & Protokolle', ['NetworkListener', 'Http', 'Imap', 'Jmap', 'WebDav', 'Certificate', 'AcmeProvider']],
  ['Mail-Annahme', ['MtaStageConnect', 'MtaStageEhlo', 'MtaStageAuth', 'MtaStageMail', 'MtaStageRcpt', 'MtaStageData', 'MtaInboundSession', 'MtaInboundThrottle', 'MtaExtensions', 'MtaMilter', 'MtaHook']],
  ['Versand & Queue', ['MtaRoute', 'MtaOutboundStrategy', 'MtaConnectionStrategy', 'MtaTlsStrategy', 'MtaDeliverySchedule', 'MtaOutboundThrottle', 'MtaQueueQuota', 'MtaVirtualQueue', 'MtaSts']],
  ['Absender-Prüfung & Reports', ['SenderAuth', 'DkimSignature', 'DkimReportSettings', 'DmarcReportSettings', 'SpfReportSettings', 'TlsReportSettings', 'DsnReportSettings', 'ReportSettings']],
  ['Spamfilter', ['SpamSettings', 'SpamClassifier', 'SpamDnsblSettings', 'SpamDnsblServer', 'SpamRule', 'SpamTag', 'SpamFileExtension', 'SpamPyzor', 'BlockedSender', 'SafeSender']],
  ['Sicherheit & Anmeldung', ['Security', 'Authentication', 'BlockedIp', 'AllowedIp', 'Role', 'OAuthClient', 'OidcProvider', 'Directory']],
  ['Speicher', ['DataStore', 'BlobStore', 'SearchStore', 'InMemoryStore', 'DataRetention', 'Cache', 'Encryption']],
  ['Telemetrie', ['Tracer', 'WebHook', 'Metrics', 'EventTracingLevel']],
  ['System', ['SystemSettings', 'DnsResolver', 'DnsServer', 'TaskManager', 'Sharing', 'Branding', 'SieveSystemInterpreter', 'SieveSystemScript']],
];

const SERVER_SET = new Set(['id', 'createdAt']);
const strip = (o) => Object.fromEntries(Object.entries(o).filter(([k]) => !SERVER_SET.has(k)));

const titleOf = (it) => it.name || it.description || it.hostname || it.url || it.address || it.ip || it.event
  || (it['@type'] ? `${it['@type']} ${it.id}` : it.id);

function ItemEditor({ obj, item, singleton, onSaved, onDeleted }) {
  const [draft, setDraft] = useState(() => strip(item));
  const [mode, setMode] = useState('form');
  const [json, setJson] = useState(() => JSON.stringify(strip(item), null, 2));
  const [jsonErr, setJsonErr] = useState('');
  const [run, busy] = useRun();
  const isNew = !item.id;

  useEffect(() => {
    setDraft(strip(item));
    setJson(JSON.stringify(strip(item), null, 2));
  }, [item]);

  const current = () => {
    if (mode !== 'json') return draft;
    try {
      return JSON.parse(json);
    } catch (e) {
      throw new Error(`JSON ungültig: ${e.message}`);
    }
  };

  const changed = useMemo(() => {
    let cur;
    try { cur = mode === 'json' ? JSON.parse(json) : draft; } catch { return null; }
    const orig = strip(item);
    const keys = new Set([...Object.keys(orig), ...Object.keys(cur)]);
    return [...keys].filter((k) => JSON.stringify(orig[k]) !== JSON.stringify(cur[k]));
  }, [draft, json, mode, item]);

  const save = () => run(async () => {
    const cur = current();
    if (isNew) {
      await J.create(obj, cur);
    } else {
      const patch = {};
      for (const k of changed || []) patch[k] = k in cur ? cur[k] : null;
      if (!Object.keys(patch).length) throw new Error('Keine Änderungen');
      await J.update(obj, singleton ? 'singleton' : item.id, patch);
    }
    onSaved();
  }, isNew ? 'Angelegt' : 'Gespeichert – zum Übernehmen ggf. „Einstellungen neu laden“');

  const switchMode = (m) => {
    if (m === 'json') setJson(JSON.stringify(draft, null, 2));
    else {
      try { setDraft(JSON.parse(json)); setJsonErr(''); } catch (e) { setJsonErr(e.message); return; }
    }
    setMode(m);
  };

  return (
    <div className="item-editor">
      <div className="ie-head">
        <div className="segmented small">
          <button className={mode === 'form' ? 'active' : ''} onClick={() => switchMode('form')}><LuListTree /> Formular</button>
          <button className={mode === 'json' ? 'active' : ''} onClick={() => switchMode('json')}><LuCode /> JSON</button>
        </div>
        <span className="spacer" />
        {changed?.length > 0 && <span className="muted small">{changed.length} Änderung(en): {changed.slice(0, 4).map(fieldLabel).join(', ')}</span>}
        <button className="btn-ghost small" onClick={() => { setDraft(strip(item)); setJson(JSON.stringify(strip(item), null, 2)); }} disabled={!changed?.length}><LuUndo2 /> Verwerfen</button>
        {!singleton && !isNew && <ConfirmButton className="btn-danger small" onConfirm={() => run(async () => { await J.destroy(obj, item.id); onDeleted(); }, 'Gelöscht')}><LuTrash2 /></ConfirmButton>}
        <button className="btn-primary" onClick={save} disabled={busy || (!isNew && !changed?.length)}><LuSave /> {isNew ? 'Anlegen' : 'Speichern'}</button>
      </div>
      {jsonErr && <div className="alert"><LuTriangleAlert /> {jsonErr}</div>}
      {mode === 'json' ? (
        <textarea className="ve-text mono json-area" value={json} onChange={(e) => setJson(e.target.value)} spellCheck={false} />
      ) : (
        <div className="ve-fields top">
          {Object.keys(draft).filter((k) => k !== '@type').map((k) => (
            <div key={k} className="ve-row">
              <span className="ve-key" title={k}>{fieldLabel(k)}</span>
              <ValueEditor k={k} value={draft[k]} onChange={(v) => setDraft((d) => ({ ...d, [k]: v }))} />
            </div>
          ))}
          {draft['@type'] && <div className="ve-row"><span className="ve-key">Variante</span><span className="badge">{draft['@type']}</span></div>}
          {Object.keys(draft).length === 0 && <div className="empty">Keine Felder. Im JSON-Modus lassen sich Werte eintragen.</div>}
        </div>
      )}
    </div>
  );
}

function ObjectPanel({ obj }) {
  const [items, setItems] = useState(null);
  const [error, setError] = useState('');
  const [sel, setSel] = useState(0);

  const load = useCallback(async (keep) => {
    try {
      const l = await J.get(obj, null);
      setItems(l);
      setError('');
      if (!keep) setSel(0);
    } catch (e) {
      setItems(null);
      setError(e.message);
    }
  }, [obj]);
  useEffect(() => { setItems(null); load(); }, [load]);

  if (error) return <PageError error={error} />;
  if (!items) return <div className="boot inline small"><div className="spinner" /></div>;

  const singleton = items.length === 1 && items[0].id === 'singleton';
  const current = sel === 'new' ? { '@type': '' } : items[sel];

  return (
    <div className="obj-panel">
      {!singleton && (
        <div className="obj-items">
          {items.map((it, i) => (
            <button key={it.id} className={`obj-item ${sel === i ? 'active' : ''}`} onClick={() => setSel(i)}>
              <span className="ellipsis">{titleOf(it)}</span>
              {it['@type'] && <em>{it['@type']}</em>}
            </button>
          ))}
          <button className={`obj-item add ${sel === 'new' ? 'active' : ''}`} onClick={() => setSel('new')}><LuPlus /> Neu (JSON)</button>
          {items.length === 0 && <div className="muted small pad">Noch keine Einträge.</div>}
        </div>
      )}
      {current && (
        <ItemEditor
          key={`${obj}-${current.id || 'new'}`}
          obj={obj}
          item={current}
          singleton={singleton}
          onSaved={() => load(true)}
          onDeleted={() => load(false)}
        />
      )}
    </div>
  );
}

export default function Settings() {
  const [obj, setObj] = useState('SystemSettings');
  const [filter, setFilter] = useState('');
  const [run, busy] = useRun();
  const [warnings, setWarnings] = useState(null);

  const reload = () => run(async () => {
    const r = await J.action('ReloadSettings');
    setWarnings(J.asArray(r?.warnings));
  }, 'Einstellungen neu geladen');

  const needle = filter.toLowerCase();

  return (
    <div className="page">
      <div className="toolbar">
        <span className="muted">Alle Stalwart-Objekte direkt bearbeiten. Felder werden aus den Daten des Servers erzeugt.</span>
        <button className="btn-ghost" onClick={reload} disabled={busy}><LuRotateCw className={busy ? 'spin' : ''} /> Einstellungen neu laden</button>
      </div>
      {warnings?.length > 0 && (
        <div className="alert"><LuTriangleAlert /> Warnungen beim Neuladen: {warnings.map((w) => (typeof w === 'string' ? w : JSON.stringify(w))).join(' · ')}</div>
      )}
      <div className="settings-layout">
        <aside className="panel glass settings-nav">
          <div className="input search"><LuSearch /><input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Objekt suchen …" /></div>
          {GROUPS.map(([g, objs]) => {
            const shown = objs.filter((o) => !needle || o.toLowerCase().includes(needle) || g.toLowerCase().includes(needle));
            if (!shown.length) return null;
            return (
              <div key={g} className="nav-group">
                <small>{g}</small>
                {shown.map((o) => (
                  <button key={o} className={`obj-link ${obj === o ? 'active' : ''}`} onClick={() => setObj(o)}>{fieldLabel(o)}</button>
                ))}
              </div>
            );
          })}
        </aside>
        <section className="panel glass settings-main">
          <div className="panel-head"><h2>{fieldLabel(obj)} <code>x:{obj}</code></h2></div>
          <ObjectPanel key={obj} obj={obj} />
        </section>
      </div>
    </div>
  );
}
