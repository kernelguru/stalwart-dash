import {
  LuLayoutDashboard, LuMailSearch, LuScrollText, LuShieldCheck, LuInbox,
  LuUsers, LuGlobe, LuSettings2, LuSmartphone, LuBellRing,
} from 'react-icons/lu';

// milestone: ab welchem Meilenstein der Bereich fertig ist (null = schon da).
export const ROUTES = [
  { path: '/', label: 'Übersicht', icon: LuLayoutDashboard, milestone: null },
  { path: '/mails', label: 'Mail-Verlauf', icon: LuMailSearch, milestone: null, text: 'Jede Mail mit Absender, Empfänger, Zeitpunkt, Status und Weg durch den Server – durchsuchbar über 90 Tage.' },
  { path: '/logs', label: 'Live-Logs', icon: LuScrollText, milestone: null, text: 'Alle Stalwart-Ereignisse live oder bis 90 Tage zurück, mit Filter und Volltextsuche.' },
  { path: '/security', label: 'Sicherheit', icon: LuShieldCheck, milestone: null, text: 'Geblockte IPs, Auth-Sperren, fehlgeschlagene Logins und DMARC/SPF/DKIM im Detail.' },
  { path: '/alerts', label: 'Alarme', icon: LuBellRing, milestone: null },
  { path: '/queue', label: 'Queue', icon: LuInbox, milestone: null, text: 'Wartende Nachrichten ansehen, sofort zustellen, verschieben oder löschen.' },
  { path: '/accounts', label: 'Konten & Postfächer', icon: LuUsers, milestone: null, text: 'Benutzer, Gruppen, Aliase, Quotas und Passwörter verwalten.' },
  { path: '/domains', label: 'Domains', icon: LuGlobe, milestone: null, text: 'Domains anlegen, DKIM-Schlüssel und DNS-Einträge prüfen.' },
  { path: '/exchange', label: 'Exchange', icon: LuSmartphone, milestone: null, text: 'Exchange/ActiveSync-Einstellungen, Autodiscover und verbundene Geräte.' },
  { path: '/settings', label: 'Server-Einstellungen', icon: LuSettings2, milestone: null, text: 'Alle Stalwart-Einstellungen, automatisch aus dem Schema der Server-Version erzeugt.' },
];
