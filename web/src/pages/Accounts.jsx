import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  LuPlus, LuSearch, LuUser, LuUsers, LuShieldCheck, LuKeyRound, LuMail, LuList, LuRefreshCw, LuTrash2,
} from 'react-icons/lu';
import * as J from '../jmap.js';
import { bytes } from '../format.js';
import {
  ChipsInput, ConfirmButton, Field, Modal, PageError, Select, TextInput, useRun,
} from '../components/ui.jsx';

const GB = 1024 ** 3;

const roleOf = (a) => a.roles?.['@type'] || 'User';
const ROLE_TEXT = { User: 'Benutzer', Admin: 'Administrator', Custom: 'Eigene Rolle' };
const TYPE_TEXT = { User: 'Benutzer', Group: 'Gruppe', Resource: 'Ressource' };

// Aliase als "name@domain" anzeigen und wieder zurückwandeln.
const aliasToText = (al, domains) => {
  const d = domains.find((x) => x.id === al.domainId);
  return `${al.name}@${d?.name ?? al.domainId}`;
};
const textToAlias = (txt, domains) => {
  const [name, dom] = txt.split('@');
  const d = domains.find((x) => x.name === dom || (x.aliases && J.setKeys(x.aliases).includes(dom)));
  if (!name || !d) throw new Error(`Alias ${txt}: Domain ${dom || '?'} ist in Stalwart nicht angelegt`);
  return { name, domainId: d.id, enable: true };
};

function QuotaBar({ used = 0, max }) {
  if (!max) return <span className="muted small">{bytes(used)} · unbegrenzt</span>;
  const pct = Math.min(100, (used / max) * 100);
  return (
    <div className="quota">
      <div className="quota-bar"><span style={{ width: `${pct}%` }} className={pct > 90 ? 'hot' : ''} /></div>
      <small className="muted">{bytes(used)} von {bytes(max)}</small>
    </div>
  );
}

function AccountModal({ account, defaultType = 'User', domains, groups, onClose, onSaved }) {
  const isNew = !account;
  const [run, busy] = useRun();
  const [type, setType] = useState(account?.['@type'] || defaultType);
  const [name, setName] = useState(account?.name || '');
  const [domainId, setDomainId] = useState(account?.domainId || domains[0]?.id || '');
  const [description, setDescription] = useState(account?.description || '');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState(account ? roleOf(account) : 'User');
  const [quotaGb, setQuotaGb] = useState(account?.quotas?.maxDiskQuota ? String(+(account.quotas.maxDiskQuota / GB).toFixed(2)) : '');
  const [aliases, setAliases] = useState(J.asArray(account?.aliases).map((a) => aliasToText(a, domains)));
  const [memberOf, setMemberOf] = useState(J.setKeys(account?.memberGroupIds));

  const save = () => run(async () => {
    const aliasList = J.toList(aliases.map((t) => textToAlias(t, domains)));
    const quotas = { ...(account?.quotas || {}) };
    if (quotaGb.trim()) quotas.maxDiskQuota = Math.round(parseFloat(quotaGb.replace(',', '.')) * GB);
    else delete quotas.maxDiskQuota;

    if (isNew) {
      if (!name.trim()) throw new Error('Name fehlt');
      const value = {
        '@type': type, name: name.trim(), domainId, description: description || null,
        aliases: aliasList, quotas, permissions: { '@type': 'Inherit' },
      };
      if (type === 'User') {
        if (!password) throw new Error('Passwort fehlt');
        Object.assign(value, {
          credentials: J.toList([{ '@type': 'Password', secret: password }]),
          roles: { '@type': role },
          memberGroupIds: J.toSet(memberOf),
          encryptionAtRest: { '@type': 'Disabled' },
        });
      }
      await J.create('Account', value);
    } else {
      const patch = { description: description || null, aliases: aliasList, quotas };
      if (type === 'User') {
        patch.memberGroupIds = J.toSet(memberOf);
        if (role !== 'Custom') patch.roles = { '@type': role };
        if (password) {
          // Nur den Passwort-Eintrag ersetzen, App-Passwörter und API-Schlüssel bleiben erhalten.
          const creds = account.credentials;
          const entries = Array.isArray(creds) ? creds.map((c, i) => [String(i), c]) : Object.entries(creds || {});
          const pw = entries.find(([, c]) => c?.['@type'] === 'Password');
          const idx = pw ? pw[0] : String(entries.length);
          patch[`credentials/${idx}`] = { '@type': 'Password', secret: password };
        }
      }
      await J.update('Account', account.id, patch);
    }
    onSaved();
    onClose();
  }, isNew ? 'Konto angelegt' : 'Konto gespeichert');

  const remove = () => run(async () => {
    await J.destroy('Account', account.id);
    onSaved();
    onClose();
  }, 'Konto gelöscht');

  return (
    <Modal
      title={isNew ? 'Neues Konto' : account.emailAddress || account.name}
      onClose={onClose}
      footer={(
        <>
          {!isNew && <ConfirmButton onConfirm={remove} disabled={busy} confirmText="Konto und Postfach löschen?"><LuTrash2 /> Löschen</ConfirmButton>}
          <span className="spacer" />
          <button className="btn-ghost" onClick={onClose}>Abbrechen</button>
          <button className="btn-primary" onClick={save} disabled={busy}>{busy ? <span className="spinner sm" /> : null} Speichern</button>
        </>
      )}
    >
      {isNew && (
        <div className="segmented">
          {['User', 'Group'].map((t) => (
            <button key={t} type="button" className={type === t ? 'active' : ''} onClick={() => setType(t)}>
              {t === 'User' ? <LuUser /> : <LuUsers />} {TYPE_TEXT[t]}
            </button>
          ))}
        </div>
      )}
      <div className="form-row">
        <Field label="Name (vor dem @)">
          <TextInput value={name} onChange={setName} disabled={!isNew} placeholder="marc" />
        </Field>
        <Field label="Domain">
          {isNew
            ? <Select value={domainId} onChange={setDomainId} options={domains.map((d) => [d.id, d.name])} />
            : <TextInput value={domains.find((d) => d.id === domainId)?.name || domainId} onChange={() => {}} disabled />}
        </Field>
      </div>
      <Field label="Anzeigename / Beschreibung">
        <TextInput value={description} onChange={setDescription} placeholder="Marc Klemenz" />
      </Field>
      {type === 'User' && (
        <div className="form-row">
          <Field label={isNew ? 'Passwort' : 'Neues Passwort'} hint={isNew ? null : 'Leer lassen, um es nicht zu ändern'}>
            <TextInput type="password" value={password} onChange={setPassword} icon={LuKeyRound} autoComplete="new-password" />
          </Field>
          <Field label="Rolle">
            {role === 'Custom'
              ? <TextInput value="Eigene Rolle (in Stalwart ändern)" onChange={() => {}} disabled />
              : <Select value={role} onChange={setRole} options={[['User', 'Benutzer'], ['Admin', 'Administrator']]} />}
          </Field>
        </div>
      )}
      <Field label="Speicherplatz (GB)" hint="Leer = unbegrenzt">
        <TextInput value={quotaGb} onChange={setQuotaGb} inputMode="decimal" placeholder="z. B. 10" />
      </Field>
      <Field label="Aliase" hint="Adresse eintippen und Enter drücken, z. B. info@klemenz.me">
        <ChipsInput values={aliases} onChange={setAliases} placeholder="alias@domain" />
      </Field>
      {type === 'User' && groups.length > 0 && (
        <Field label="Gruppen">
          <div className="pick-list">
            {groups.map((g) => (
              <button
                type="button"
                key={g.id}
                className={`pick ${memberOf.includes(g.id) ? 'on' : ''}`}
                onClick={() => setMemberOf((m) => (m.includes(g.id) ? m.filter((x) => x !== g.id) : [...m, g.id]))}
              >
                <LuUsers /> {g.emailAddress || g.name}
              </button>
            ))}
          </div>
        </Field>
      )}
    </Modal>
  );
}

function ListModal({ list: ml, domains, onClose, onSaved }) {
  const isNew = !ml;
  const [run, busy] = useRun();
  const [name, setName] = useState(ml?.name || '');
  const [domainId, setDomainId] = useState(ml?.domainId || domains[0]?.id || '');
  const [description, setDescription] = useState(ml?.description || '');
  const [recipients, setRecipients] = useState(J.setKeys(ml?.recipients));

  const save = () => run(async () => {
    const value = { description: description || null, recipients: J.toSet(recipients) };
    if (isNew) await J.create('MailingList', { ...value, name: name.trim(), domainId, aliases: {} });
    else await J.update('MailingList', ml.id, value);
    onSaved();
    onClose();
  }, 'Verteiler gespeichert');

  const remove = () => run(async () => {
    await J.destroy('MailingList', ml.id);
    onSaved();
    onClose();
  }, 'Verteiler gelöscht');

  return (
    <Modal
      title={isNew ? 'Neuer Verteiler' : ml.emailAddress}
      onClose={onClose}
      footer={(
        <>
          {!isNew && <ConfirmButton onConfirm={remove} disabled={busy}><LuTrash2 /> Löschen</ConfirmButton>}
          <span className="spacer" />
          <button className="btn-ghost" onClick={onClose}>Abbrechen</button>
          <button className="btn-primary" onClick={save} disabled={busy}>Speichern</button>
        </>
      )}
    >
      <div className="form-row">
        <Field label="Name (vor dem @)"><TextInput value={name} onChange={setName} disabled={!isNew} placeholder="familie" /></Field>
        <Field label="Domain">
          {isNew ? <Select value={domainId} onChange={setDomainId} options={domains.map((d) => [d.id, d.name])} />
            : <TextInput value={domains.find((d) => d.id === domainId)?.name || ''} onChange={() => {}} disabled />}
        </Field>
      </div>
      <Field label="Beschreibung"><TextInput value={description} onChange={setDescription} /></Field>
      <Field label="Empfänger" hint="Adressen eintippen und Enter drücken">
        <ChipsInput values={recipients} onChange={setRecipients} placeholder="adresse@example.org" />
      </Field>
    </Modal>
  );
}

export default function Accounts() {
  const [tab, setTab] = useState('User');
  const [accounts, setAccounts] = useState(null);
  const [lists, setLists] = useState([]);
  const [domains, setDomains] = useState([]);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [edit, setEdit] = useState(undefined); // undefined = zu, null = neu
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [a, d, m] = await Promise.all([
        J.list('Account'), J.list('Domain'),
        J.list('MailingList').catch(() => ({ list: [] })),
      ]);
      setAccounts(a.list);
      setDomains(d.list);
      setLists(m.list);
      setError('');
    } catch (e) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => { load(); }, [load]);

  const groups = useMemo(() => (accounts || []).filter((a) => a['@type'] === 'Group'), [accounts]);
  const needle = search.trim().toLowerCase();
  const match = (x) => !needle || JSON.stringify([x.name, x.emailAddress, x.description, x.aliases]).toLowerCase().includes(needle);
  const shown = tab === 'List'
    ? lists.filter(match)
    : (accounts || []).filter((a) => (a['@type'] || 'User') === tab && match(a));

  const counts = {
    User: (accounts || []).filter((a) => (a['@type'] || 'User') === 'User').length,
    Group: groups.length,
    List: lists.length,
  };

  return (
    <div className="page">
      <div className="filters glass">
        <div className="segmented small">
          <button className={tab === 'User' ? 'active' : ''} onClick={() => setTab('User')}><LuUser /> Benutzer <b>{counts.User}</b></button>
          <button className={tab === 'Group' ? 'active' : ''} onClick={() => setTab('Group')}><LuUsers /> Gruppen <b>{counts.Group}</b></button>
          <button className={tab === 'List' ? 'active' : ''} onClick={() => setTab('List')}><LuList /> Verteiler <b>{counts.List}</b></button>
        </div>
        <div className="input search"><LuSearch /><input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Name, Adresse, Alias …" /></div>
        <button className="icon-btn" onClick={load} title="Neu laden"><LuRefreshCw className={loading ? 'spin' : ''} /></button>
        <button className="btn-primary" onClick={() => setEdit(null)} disabled={!domains.length}><LuPlus /> {tab === 'List' ? 'Verteiler' : 'Konto'}</button>
      </div>
      <PageError error={error} />
      {!domains.length && accounts && <div className="alert info">Lege zuerst unter „Domains“ eine Domain an.</div>}

      <div className="card-grid">
        {shown.map((a) => (
          <button key={a.id} className="acct glass" onClick={() => setEdit(a)}>
            <div className="acct-head">
              <div className={`avatar ${tab === 'Group' ? 'grp' : tab === 'List' ? 'lst' : ''}`}>
                {tab === 'User' ? (a.description || a.name || '?').slice(0, 1).toUpperCase() : tab === 'Group' ? <LuUsers /> : <LuList />}
              </div>
              <div className="acct-meta">
                <b className="ellipsis">{a.description || a.name}</b>
                <span className="ellipsis muted"><LuMail /> {a.emailAddress || a.name}</span>
              </div>
              {tab === 'User' && roleOf(a) !== 'User' && <span className="badge"><LuShieldCheck /> {ROLE_TEXT[roleOf(a)]}</span>}
            </div>
            {tab === 'List' ? (
              <small className="muted">{J.setKeys(a.recipients).length} Empfänger</small>
            ) : (
              <>
                <QuotaBar used={a.usedDiskQuota} max={a.quotas?.maxDiskQuota} />
                {J.asArray(a.aliases).length > 0 && (
                  <div className="chips">{J.asArray(a.aliases).slice(0, 4).map((al) => <span key={al.name + al.domainId} className="kv">{aliasToText(al, domains)}</span>)}</div>
                )}
              </>
            )}
          </button>
        ))}
      </div>
      {accounts && shown.length === 0 && <div className="empty">Keine Einträge.</div>}
      {!accounts && !error && <div className="boot inline small"><div className="spinner" /></div>}

      {edit !== undefined && tab !== 'List' && (
        <AccountModal account={edit} defaultType={tab} domains={domains} groups={groups} onClose={() => setEdit(undefined)} onSaved={load} />
      )}
      {edit !== undefined && tab === 'List' && (
        <ListModal list={edit} domains={domains} onClose={() => setEdit(undefined)} onSaved={load} />
      )}
    </div>
  );
}
