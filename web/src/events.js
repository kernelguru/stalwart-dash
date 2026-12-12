// Deutsche Bezeichnungen und Farben für Stalwart-Ereignisse.
// tone: ok | bad | warn | info | muted
const L = {
  'smtp.connection-start': ['Verbindung aufgebaut', 'muted'],
  'smtp.connection-end': ['Verbindung beendet', 'muted'],
  'smtp.ehlo': ['EHLO', 'muted'],
  'smtp.mail-from': ['Absender (MAIL FROM)', 'info'],
  'smtp.rcpt-to': ['Empfänger (RCPT TO)', 'info'],
  'smtp.mailbox-does-not-exist': ['Postfach existiert nicht', 'bad'],
  'smtp.relay-not-allowed': ['Relay nicht erlaubt', 'bad'],
  'smtp.rcpt-to-greylisted': ['Greylisting', 'warn'],
  'smtp.too-many-recipients': ['Zu viele Empfänger', 'bad'],
  'smtp.too-many-invalid-rcpt': ['Zu viele ungültige Empfänger', 'bad'],
  'smtp.message-too-large': ['Nachricht zu groß', 'bad'],
  'smtp.message-parse-failed': ['Nachricht fehlerhaft', 'bad'],
  'smtp.loop-detected': ['Mail-Schleife', 'bad'],
  'smtp.mail-from-unauthenticated': ['Absender nicht angemeldet', 'bad'],
  'smtp.mail-from-unauthorized': ['Absender nicht erlaubt', 'bad'],
  'smtp.mail-from-not-allowed': ['Absender nicht erlaubt', 'bad'],
  'smtp.rate-limit-exceeded': ['Ratenlimit erreicht', 'warn'],
  'smtp.concurrency-limit-exceeded': ['Verbindungslimit erreicht', 'warn'],
  'smtp.spf-from-pass': ['SPF bestanden', 'ok'],
  'smtp.spf-from-fail': ['SPF fehlgeschlagen', 'bad'],
  'smtp.dkim-pass': ['DKIM bestanden', 'ok'],
  'smtp.dkim-fail': ['DKIM fehlgeschlagen', 'bad'],
  'smtp.dmarc-pass': ['DMARC bestanden', 'ok'],
  'smtp.dmarc-fail': ['DMARC fehlgeschlagen', 'bad'],
  'smtp.iprev-pass': ['Reverse-DNS passt', 'ok'],
  'smtp.iprev-fail': ['Reverse-DNS passt nicht', 'warn'],
  'smtp.arc-pass': ['ARC bestanden', 'ok'],
  'smtp.arc-fail': ['ARC fehlgeschlagen', 'warn'],
  'queue.message-queued': ['In die Queue gestellt', 'info'],
  'queue.authenticated-message-queued': ['Zum Versand angenommen', 'info'],
  'queue.dsn-queued': ['Zustellbericht erzeugt', 'warn'],
  'queue.report-queued': ['Report erzeugt', 'muted'],
  'queue.rescheduled': ['Neu eingeplant', 'warn'],
  'queue.quota-exceeded': ['Queue-Quota überschritten', 'bad'],
  'queue.rate-limit-exceeded': ['Queue-Ratenlimit', 'warn'],
  'queue.back-pressure': ['Queue überlastet', 'bad'],
  'delivery.attempt-start': ['Zustellversuch', 'muted'],
  'delivery.delivered': ['Zugestellt', 'ok'],
  'delivery.failed': ['Vorübergehend fehlgeschlagen', 'warn'],
  'delivery.completed': ['Zustellung abgeschlossen', 'muted'],
  'delivery.rcpt-to-rejected': ['Empfänger abgelehnt', 'bad'],
  'delivery.message-rejected': ['Nachricht abgelehnt', 'bad'],
  'delivery.mail-from-rejected': ['Absender abgelehnt', 'bad'],
  'delivery.connect-error': ['Verbindungsfehler', 'warn'],
  'delivery.mx-lookup-failed': ['MX-Abfrage fehlgeschlagen', 'bad'],
  'delivery.null-mx': ['Domain nimmt keine Mails an', 'bad'],
  'delivery.start-tls-error': ['STARTTLS-Fehler', 'warn'],
  'delivery.dsn-perm-fail': ['Unzustellbar (Bounce)', 'bad'],
  'delivery.dsn-temp-fail': ['Verzögerung gemeldet', 'warn'],
  'delivery.double-bounce': ['Doppel-Bounce verworfen', 'bad'],
  'message-ingest.ham': ['Im Postfach abgelegt', 'ok'],
  'message-ingest.spam': ['Als Spam abgelegt', 'warn'],
  'message-ingest.duplicate': ['Duplikat verworfen', 'muted'],
  'message-ingest.error': ['Ablage fehlgeschlagen', 'bad'],
  'message-ingest.imap-append': ['Per IMAP abgelegt', 'muted'],
  'message-ingest.jmap-append': ['Per JMAP abgelegt', 'muted'],
  'spam.classify': ['Spamfilter-Bewertung', 'info'],
  'auth.success': ['Anmeldung erfolgreich', 'ok'],
  'auth.failed': ['Anmeldung fehlgeschlagen', 'bad'],
  'auth.challenge': ['Login angefordert (401)', 'muted'],
  'auth.too-many-attempts': ['Zu viele Anmeldeversuche', 'bad'],
  'auth.error': ['Anmeldefehler', 'bad'],
  'security.authentication-ban': ['IP gesperrt (Logins)', 'bad'],
  'security.abuse-ban': ['IP gesperrt (Missbrauch)', 'bad'],
  'security.scan-ban': ['IP gesperrt (Scan)', 'bad'],
  'security.loiter-ban': ['IP gesperrt (Hängende Verbindung)', 'bad'],
  'security.ip-blocked': ['Geblockte IP abgewiesen', 'bad'],
  'security.ip-unauthorized': ['IP nicht berechtigt', 'bad'],
  'security.unauthorized': ['Zugriff verweigert', 'bad'],
};

export const eventLabel = (type) => L[type]?.[0] ?? type;
export const eventTone = (type) => L[type]?.[1] ?? 'muted';

export const GROUPS = [
  { key: 'smtp', label: 'SMTP' },
  { key: 'queue', label: 'Queue' },
  { key: 'delivery', label: 'Zustellung' },
  { key: 'message-ingest', label: 'Postfach' },
  { key: 'spam', label: 'Spam' },
  { key: 'auth', label: 'Anmeldung' },
  { key: 'security', label: 'Sicherheit' },
];

const HIDDEN = new Set(['_time', '_msg', '_stream', '_stream_id', 'event', 'group', 'eventId', 'source', 'client_ip']);

// Reihenfolge der wichtigsten Felder zuerst.
const ORDER = ['from', 'to', 'accountName', 'remoteIp', 'ip', 'via_proxy', 'hostname', 'domain', 'code', 'details', 'reason', 'result', 'size', 'queueId', 'spanId'];
const FIELD_LABELS = {
  from: 'Von', to: 'An', accountName: 'Konto', remoteIp: 'IP', ip: 'IP', hostname: 'Host', domain: 'Domain',
  code: 'Code', details: 'Details', reason: 'Grund', result: 'Ergebnis', size: 'Größe', queueId: 'Queue-ID',
  spanId: 'Span', listenerId: 'Listener', elapsed: 'Dauer', total: 'Gesamt', id: 'ID', messageId: 'Message-ID',
  subject: 'Betreff', localPort: 'Port', remotePort: 'Quellport', tls: 'TLS', attempt: 'Versuch',
  via_proxy: 'Über', origEvent: 'Original',
};

export const eventFields = (ev) => {
  const keys = Object.keys(ev).filter((k) => !HIDDEN.has(k) && ev[k] !== '');
  keys.sort((a, b) => {
    const ia = ORDER.indexOf(a);
    const ib = ORDER.indexOf(b);
    return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib) || a.localeCompare(b);
  });
  return keys.map((k) => ({ key: k, label: FIELD_LABELS[k] || k, value: ev[k] }));
};

export const evTime = (ev) => new Date(ev._time);

export const fmtClock = (d) => d.toLocaleTimeString('de-DE', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
export const fmtDateTime = (d) => d.toLocaleString('de-DE', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' });
