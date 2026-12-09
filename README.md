# stalwart-dash

Eigenes Web-Dashboard und (bald) iOS-Admin-App für die **Community Edition** von [Stalwart](https://stalw.art) 1.2.
Es zeigt Mailverkehr, Abweisungen, Sicherheit und Server-Zustand an einer Stelle, ohne Enterprise-Lizenz.

Die Daten kommen ausschließlich über offizielle Schnittstellen von Stalwart:

| Quelle | Wofür |
|---|---|
| Prometheus-Endpoint `/metrics/prometheus` | Zähler und Live-Werte, von VictoriaMetrics alle 15 s abgeholt und 90 Tage gespeichert |
| JMAP-Management-API `/jmap/` | Login-Prüfung, Konten, Verteiler, Domains, Queue, Exchange und alle Server-Einstellungen |
| Telemetrie-Webhooks | Ereignisse (SMTP, Queue, Zustellung, Anmeldung, Sicherheit), signiert per HMAC, in VictoriaLogs 90 Tage gespeichert |

## Stand

| Meilenstein | Inhalt | Status |
|---|---|---|
| 1 | Backend, Login mit Stalwart-Admin, Metriken, Übersichts-Dashboard | ✅ |
| 2 | Mail-Verlauf pro Nachricht (90 Tage), Live-Logs, Sicherheitsseite | ✅ |
| 3 | Verwaltung: Konten, Postfächer, Domains, Queue, Exchange, Server-Einstellungen | ✅ |
| 4 | iOS-App (SwiftUI, Liquid Glass), Build als unsignierte IPA | offen |
| 5 | Alerts, Push, Widget | offen |

## Installation

### 1. Prometheus-Exporter in Stalwart einschalten

In der Stalwart-WebUI unter **Einstellungen › Telemetrie › Metriken › Prometheus** den Exporter aktivieren und einen
Benutzer (`authUsername`) und ein Passwort (`authSecret`) setzen. Ohne Zugangsdaten wäre `/metrics/prometheus`
über `mail.klemenz.me` öffentlich lesbar.

Test:

```bash
curl -u prometheus:PASSWORT https://mail.klemenz.me/metrics/prometheus | head
```

### 2. DNS

`dash.klemenz.me` als A/AAAA (oder CNAME auf `mail.klemenz.me`) bei deSEC anlegen.

### 3. Container starten

```bash
git clone https://github.com/kernelguru/stalwart-dash.git
cd stalwart-dash
cp .env.example .env   # Werte anpassen
docker compose up -d
```

Das Image wird von GitHub Actions nach `ghcr.io/kernelguru/stalwart-dash` gebaut. Zum lokalen Bauen:
`docker compose build`.

### 4. Caddy

```caddy
dash.klemenz.me {
	encode zstd gzip
	reverse_proxy 127.0.0.1:8090
}
```

Läuft Caddy selbst in Docker, siehe `deploy/Caddyfile.example` und das auskommentierte Netzwerk in
`docker-compose.yml`.

### 5. Webhook für Mail-Verlauf und Logs

In der `.env` ein `WEBHOOK_SECRET` setzen (z. B. `openssl rand -hex 32`) und den Container neu starten.
Dann im Dashboard unter **Mail-Verlauf** auf **In Stalwart einrichten** klicken. Das Dashboard legt per JMAP
(`x:WebHook/set`) einen Webhook in Stalwart an:

- Ziel `https://dash.klemenz.me/webhook/stalwart` (änderbar, im selben Docker-Netz auch `http://stalwart-dash:8080/webhook/stalwart`)
- Level `debug`, aber nur die benötigten Ereignistypen (`eventsPolicy: include`)
- Signatur per HMAC-SHA256 mit `WEBHOOK_SECRET`; unsignierte oder falsch signierte Anfragen lehnt das Dashboard ab

Manuell geht es auch in der Stalwart-WebUI unter **Einstellungen › Telemetrie › Webhooks** mit denselben Werten.

### 6. Anmelden

`https://dash.klemenz.me` öffnen und mit dem **Stalwart-Admin-Konto** anmelden. Das Dashboard prüft die
Zugangsdaten direkt bei Stalwart (`x:Account/query`); nur Konten mit Verwaltungsrechten kommen rein.
Für Konten mit Zwei-Faktor-Anmeldung einen API-Schlüssel (`API_…`) aus dem Stalwart Account Manager verwenden.

Passwörter werden nicht gespeichert, nur im RAM für die Dauer der Sitzung (`SESSION_TTL`, Standard 12 h).
Nach 5 Fehlversuchen pro Minute und IP wird der Login kurz gesperrt.

## Konfiguration

| Variable | Standard | Bedeutung |
|---|---|---|
| `STALWART_URL` | – | Basis-URL von Stalwart |
| `STALWART_INSECURE_TLS` | `false` | TLS-Prüfung abschalten (nur intern) |
| `VM_URL` | `http://victoriametrics:8428` | VictoriaMetrics |
| `VL_URL` | `http://victorialogs:9428` | VictoriaLogs |
| `WEBHOOK_SECRET` | – | HMAC-Schlüssel für die Stalwart-Webhooks |
| `METRIC_PREFIX` | `stalwart_` | Präfix der Metriknamen |
| `SCRAPE_JOB` | `stalwart` | `job` aus `deploy/scrape.yml` |
| `SESSION_TTL` | `12h` | Gültigkeit der Anmeldung |
| `COOKIE_SECURE` | `true` | Cookie nur über HTTPS |
| `TRUST_PROXY` | `true` | Client-IP aus `X-Forwarded-For` (Caddy) |
| `STALWART_METRICS_*` | – | Ziel und Zugangsdaten für den Prometheus-Scrape |

## API (für Web-GUI und App)

Anmeldung per Cookie (Web) oder `Authorization: Bearer <token>` (App). Das Token liefert der Login.

| Methode | Pfad | |
|---|---|---|
| `POST` | `/api/v1/auth/login` | `{username, password}` oder `{apiKey}` |
| `POST` | `/api/v1/auth/logout` | |
| `GET` | `/api/v1/auth/me` | angemeldeter Benutzer |
| `GET` | `/api/v1/status` | Erreichbarkeit von Stalwart und VictoriaMetrics |
| `GET` | `/api/v1/overview` | Kennzahlen der letzten 24 h inkl. Vortag |
| `GET` | `/api/v1/timeseries?range=24h\|7d\|30d\|90d` | Verläufe für das Diagramm |
| `GET` | `/api/v1/mails?range=&q=&direction=&status=&before=` | Mail-Verlauf |
| `GET` | `/api/v1/mails/detail?queueId=&spanId=&t=` | alle Ereignisse einer Mail |
| `GET` | `/api/v1/events/live?since=` | Live-Ereignisse (Sequenznummer) |
| `GET` | `/api/v1/events?range=&q=&groups=` | Ereignissuche |
| `GET` | `/api/v1/security?range=` | auffällige IPs, Konten, Domains, Sperren |
| `GET` | `/api/v1/webhook` | Webhook-Status |
| `POST` | `/api/v1/webhook/setup` | Webhook in Stalwart anlegen/aktualisieren |
| `POST` | `/api/v1/jmap` | Verwaltungsaufrufe an Stalwart (`{methodCalls}`, nur `x:…`-Methoden, max. 32) |
| `POST` | `/webhook/stalwart` | Empfang von Stalwart (HMAC, kein Login) |

## Verwaltung

- **Konten & Postfächer:** Benutzer, Gruppen und Verteiler anlegen, bearbeiten, löschen; Passwort, Rolle, Speicherplatz,
  Aliase und Gruppen. Beim Passwortwechsel wird nur der Passwort-Eintrag ersetzt, App-Passwörter und API-Schlüssel bleiben.
- **Domains:** Alias-Domains, Catch-all, Plus-Adressen, Relay, Report-Adresse und die von Stalwart erwarteten DNS-Einträge zum Kopieren.
- **Queue:** wartende Nachrichten mit Status je Empfänger, „Jetzt zustellen“, verwerfen, Queue pausieren/fortsetzen.
- **Exchange:** EWS/ActiveSync/Autodiscover ein- und ausschalten und Grenzwerte setzen.
- **Server-Einstellungen:** rund 70 Stalwart-Objekte. Der Editor erzeugt die Felder aus den Daten, die der Server
  liefert, und hat einen JSON-Modus. Gespeichert werden nur geänderte Felder; danach ggf. „Einstellungen neu laden“.

Alle Änderungen laufen mit den Rechten des angemeldeten Stalwart-Admins und werden im Container-Log protokolliert.

## Entwicklung

```bash
cd web && npm install && npm run build && cd ..
STALWART_URL=https://mail.klemenz.me VM_URL=http://localhost:8428 COOKIE_SECURE=false go run ./cmd/stalwart-dash
```

Das Backend ist reines Go ohne externe Abhängigkeiten, die Web-GUI React mit esbuild.

## Lizenz

Stalwart wird nicht verändert, das Dashboard nutzt nur dessen offizielle Schnittstellen.
