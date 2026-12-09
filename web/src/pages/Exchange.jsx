import { useEffect, useState } from 'react';
import { LuSmartphone, LuSave, LuInfo } from 'react-icons/lu';
import * as J from '../jmap.js';
import { Field, PageError, Select, TextInput, Toggle, useRun } from '../components/ui.jsx';

const EWS = [
  ['exchange2010Sp2', 'Exchange 2010 SP2'],
  ['exchange2013', 'Exchange 2013'],
  ['exchange2013Sp1', 'Exchange 2013 SP1'],
  ['exchange2016', 'Exchange 2016'],
];

const MB = 1024 * 1024;

export default function Exchange() {
  const [orig, setOrig] = useState(null);
  const [v, setV] = useState(null);
  const [error, setError] = useState('');
  const [run, busy] = useRun();

  const load = () => J.getSingleton('Exchange').then((x) => {
    setOrig(x);
    setV({
      enable: !!x?.enable,
      ewsVersion: x?.ewsVersion || 'exchange2016',
      maxDevices: String(x?.maxDevices ?? 16),
      maxHeartbeatMin: String(Math.round((x?.maxHeartbeat ?? 3540000) / 60000)),
      maxRequestMb: String(Math.round((x?.maxRequestSize ?? 52428800) / MB)),
      maxObjectKb: String(Math.round((x?.maxObjectSize ?? 262144) / 1024)),
    });
    setError('');
  }).catch((e) => setError(e.message));
  useEffect(() => { load(); }, []);

  const set = (k) => (val) => setV((o) => ({ ...o, [k]: val }));

  const save = () => run(async () => {
    const int = (s, name, min, max) => {
      const n = parseInt(s, 10);
      if (Number.isNaN(n) || n < min || n > max) throw new Error(`${name}: Wert zwischen ${min} und ${max} angeben`);
      return n;
    };
    await J.update('Exchange', 'singleton', {
      enable: v.enable,
      ewsVersion: v.ewsVersion,
      maxDevices: int(v.maxDevices, 'Geräte pro Konto', 1, 1024),
      maxHeartbeat: int(v.maxHeartbeatMin, 'Heartbeat', 1, 59) * 60000,
      maxRequestSize: int(v.maxRequestMb, 'Anfragegröße', 1, 4096) * MB,
      maxObjectSize: int(v.maxObjectKb, 'Objektgröße', 1, 1048576) * 1024,
    });
    await load();
  }, 'Exchange-Einstellungen gespeichert');

  if (!v) return error ? <PageError error={error} /> : <div className="boot inline"><div className="spinner" /></div>;

  return (
    <div className="page narrow">
      <PageError error={error} />
      <section className="panel glass">
        <div className="panel-head">
          <div>
            <h2><LuSmartphone /> Exchange, ActiveSync und Autodiscover</h2>
            <p className="muted">Damit verbinden sich Outlook, das iPhone (Konto-Typ „Exchange“) und Android-Mail direkt mit Mail, Kalender und Kontakten.</p>
          </div>
          <Toggle checked={v.enable} onChange={set('enable')} label={v.enable ? 'Aktiv' : 'Aus'} />
        </div>

        <div className="form-row">
          <Field label="EWS-Version für Clients">
            <Select value={v.ewsVersion} onChange={set('ewsVersion')} options={EWS} />
          </Field>
          <Field label="Geräte pro Konto (ActiveSync)" hint="1–1024">
            <TextInput value={v.maxDevices} onChange={set('maxDevices')} inputMode="numeric" />
          </Field>
        </div>
        <div className="form-row three">
          <Field label="Max. Heartbeat (Minuten)" hint="Wie lange ein Gerät auf Änderungen wartet, max. 59">
            <TextInput value={v.maxHeartbeatMin} onChange={set('maxHeartbeatMin')} inputMode="numeric" />
          </Field>
          <Field label="Max. Anfragegröße (MB)">
            <TextInput value={v.maxRequestMb} onChange={set('maxRequestMb')} inputMode="numeric" />
          </Field>
          <Field label="Max. Exchange-Daten je Objekt (KB)">
            <TextInput value={v.maxObjectKb} onChange={set('maxObjectKb')} inputMode="numeric" />
          </Field>
        </div>

        <div className="row-gap end">
          <button className="btn-primary" onClick={save} disabled={busy || !orig}><LuSave /> Speichern</button>
        </div>
      </section>

      <section className="panel glass">
        <div className="panel-head"><h2><LuInfo /> Einrichtung auf Geräten</h2></div>
        <ul className="plain">
          <li>Autodiscover braucht passende DNS-Einträge. Welche Stalwart erwartet, steht unter <b>Domains › DNS-Einträge</b>.</li>
          <li>iPhone: Einstellungen › Mail › Accounts › Account hinzufügen › Microsoft Exchange, E-Mail-Adresse eingeben und „Anmelden“ wählen.</li>
          <li>Eine Liste der verbundenen ActiveSync-Geräte bietet die Stalwart-API derzeit nicht an.</li>
        </ul>
      </section>
    </div>
  );
}
