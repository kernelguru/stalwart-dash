import { useCallback, useEffect, useState } from 'react';
import {
  LuGlobe, LuPlus, LuRefreshCw, LuTrash2, LuCopy, LuKeyRound, LuShieldCheck, LuMailPlus, LuFileText,
} from 'react-icons/lu';
import * as J from '../jmap.js';
import {
  ChipsInput, ConfirmButton, Field, Modal, PageError, Select, TextInput, Toggle, useRun, useToast,
} from '../components/ui.jsx';

const MODE = { Automatic: 'automatisch', Manual: 'manuell' };

function DnsZone({ zone }) {
  const toast = useToast();
  if (!zone) return <div className="empty">Stalwart liefert für diese Domain keine Zonendaten.</div>;
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(zone);
      toast('DNS-Einträge kopiert');
    } catch {
      toast('Kopieren nicht möglich – bitte markieren und kopieren', true);
    }
  };
  return (
    <div className="zone">
      <div className="zone-head">
        <span className="muted small">Diese Einträge erwartet Stalwart (für deSEC u. a. kopieren)</span>
        <button className="btn-ghost small" onClick={copy}><LuCopy /> Kopieren</button>
      </div>
      <pre className="raw">{zone}</pre>
    </div>
  );
}

function DomainModal({ domain, onClose, onSaved }) {
  const isNew = !domain;
  const [run, busy] = useRun();
  const [tab, setTab] = useState('general');
  const [name, setName] = useState(domain?.name || '');
  const [enable, setEnable] = useState(domain?.enable ?? true);
  const [description, setDescription] = useState(domain?.description || '');
  const [aliases, setAliases] = useState(J.setKeys(domain?.aliases));
  const [catchAll, setCatchAll] = useState(domain?.catchAllAddress || '');
  const [sub, setSub] = useState(domain?.subAddressing?.['@type'] || 'Enabled');
  const [relay, setRelay] = useState(domain?.allowRelaying ?? false);
  const [report, setReport] = useState(domain?.reportAddressUri ?? 'mailto:postmaster');

  const save = () => run(async () => {
    const value = {
      enable,
      description: description || null,
      aliases: J.toSet(aliases),
      catchAllAddress: catchAll.trim() || null,
      allowRelaying: relay,
      reportAddressUri: report.trim() || null,
    };
    if (sub !== 'Custom') value.subAddressing = { '@type': sub };
    if (isNew) {
      if (!name.trim()) throw new Error('Domainname fehlt');
      await J.create('Domain', {
        ...value,
        name: name.trim().toLowerCase(),
        certificateManagement: { '@type': 'Manual' },
        dnsManagement: { '@type': 'Manual' },
      });
    } else {
      await J.update('Domain', domain.id, value);
    }
    onSaved();
    onClose();
  }, isNew ? 'Domain angelegt' : 'Domain gespeichert');

  const remove = () => run(async () => {
    await J.destroy('Domain', domain.id);
    onSaved();
    onClose();
  }, 'Domain gelöscht');

  return (
    <Modal
      wide={tab === 'dns'}
      title={isNew ? 'Neue Domain' : domain.name}
      onClose={onClose}
      footer={(
        <>
          {!isNew && <ConfirmButton onConfirm={remove} disabled={busy} confirmText="Domain samt Konten löschen?"><LuTrash2 /> Löschen</ConfirmButton>}
          <span className="spacer" />
          <button className="btn-ghost" onClick={onClose}>Abbrechen</button>
          {tab === 'general' && <button className="btn-primary" onClick={save} disabled={busy}>Speichern</button>}
        </>
      )}
    >
      {!isNew && (
        <div className="segmented">
          <button className={tab === 'general' ? 'active' : ''} onClick={() => setTab('general')}><LuGlobe /> Allgemein</button>
          <button className={tab === 'dns' ? 'active' : ''} onClick={() => setTab('dns')}><LuFileText /> DNS-Einträge</button>
        </div>
      )}
      {tab === 'dns' ? <DnsZone zone={domain.dnsZoneFile} /> : (
        <>
          <div className="form-row">
            <Field label="Domain"><TextInput value={name} onChange={setName} disabled={!isNew} placeholder="klemenz.me" /></Field>
            <Field label="Aktiv"><Toggle checked={enable} onChange={setEnable} label={enable ? 'Ja' : 'Nein'} /></Field>
          </div>
          <Field label="Beschreibung"><TextInput value={description} onChange={setDescription} /></Field>
          <Field label="Alias-Domains" hint="Mails an diese Domains landen in denselben Postfächern">
            <ChipsInput values={aliases} onChange={setAliases} placeholder="andere-domain.de" />
          </Field>
          <Field label="Catch-all-Adresse" hint="Bekommt Mails an unbekannte Empfänger dieser Domain. Leer = abweisen.">
            <TextInput value={catchAll} onChange={setCatchAll} icon={LuMailPlus} placeholder="marc@klemenz.me" />
          </Field>
          <div className="form-row">
            <Field label="Plus-Adressen (name+xyz@)">
              {sub === 'Custom'
                ? <TextInput value="Eigene Regel (in Stalwart ändern)" onChange={() => {}} disabled />
                : <Select value={sub} onChange={setSub} options={[['Enabled', 'Erlaubt'], ['Disabled', 'Aus']]} />}
            </Field>
            <Field label="Relay für fremde Empfänger"><Toggle checked={relay} onChange={setRelay} label={relay ? 'Erlaubt' : 'Aus'} /></Field>
          </div>
          <Field label="Adresse für DMARC/TLS-Reports" hint="Leer = keine Reports">
            <TextInput value={report} onChange={setReport} placeholder="mailto:postmaster" />
          </Field>
        </>
      )}
    </Modal>
  );
}

export default function Domains() {
  const [domains, setDomains] = useState(null);
  const [error, setError] = useState('');
  const [edit, setEdit] = useState(undefined);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setDomains((await J.list('Domain')).list);
      setError('');
    } catch (e) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => { load(); }, [load]);

  return (
    <div className="page">
      <div className="toolbar">
        <span className="muted">{domains ? `${domains.length} Domain(s)` : ''}</span>
        <div className="row-gap">
          <button className="icon-btn" onClick={load} title="Neu laden"><LuRefreshCw className={loading ? 'spin' : ''} /></button>
          <button className="btn-primary" onClick={() => setEdit(null)}><LuPlus /> Domain</button>
        </div>
      </div>
      <PageError error={error} />
      <div className="card-grid">
        {(domains || []).map((d) => (
          <button key={d.id} className="acct glass" onClick={() => setEdit(d)}>
            <div className="acct-head">
              <div className="avatar"><LuGlobe /></div>
              <div className="acct-meta">
                <b className="ellipsis">{d.name}</b>
                <span className="muted ellipsis">{d.description || (J.setKeys(d.aliases).length ? `+ ${J.setKeys(d.aliases).join(', ')}` : 'Keine Alias-Domains')}</span>
              </div>
              <span className={`badge ${d.enable === false ? 'off' : 'on'}`}>{d.enable === false ? 'Inaktiv' : 'Aktiv'}</span>
            </div>
            <div className="chips">
              <span className="kv"><LuKeyRound /> DKIM {MODE[d.dkimManagement?.['@type']] || '—'}</span>
              <span className="kv"><LuFileText /> DNS {MODE[d.dnsManagement?.['@type']] || '—'}</span>
              <span className="kv"><LuShieldCheck /> TLS {MODE[d.certificateManagement?.['@type']] || '—'}</span>
              {d.catchAllAddress && <span className="kv"><LuMailPlus /> Catch-all {d.catchAllAddress}</span>}
            </div>
          </button>
        ))}
      </div>
      {domains && domains.length === 0 && <div className="empty">Noch keine Domain angelegt.</div>}
      {!domains && !error && <div className="boot inline small"><div className="spinner" /></div>}
      {edit !== undefined && <DomainModal domain={edit} onClose={() => setEdit(undefined)} onSaved={load} />}
    </div>
  );
}
