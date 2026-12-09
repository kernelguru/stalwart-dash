# stalwart-dash

Eigenes Web-Dashboard und (bald) iOS-Admin-App für die **Community Edition** von [Stalwart](https://stalw.art) 1.2.
Es zeigt Mailverkehr, Abweisungen, Sicherheit und Server-Zustand an einer Stelle, ohne Enterprise-Lizenz.

Die Daten kommen ausschließlich über offizielle Schnittstellen von Stalwart:

| Quelle | Wofür |
|---|---|
| Prometheus-Endpoint `/metrics/prometheus` | Zähler und Live-Werte, von VictoriaMetrics alle 15 s abgeholt und 90 Tage gespeichert |
| JMAP-Management-API `/jmap/` | Login-Prüfung, später Konten, Domains, Queue und Einstellungen |
| Telemetrie-Webhooks *(Meilenstein 2)* | Verlauf jeder einzelnen Mail und Live-Logs |

## Stand

| Meilenstein | Inhalt | Status |
|---|---|---|
| 1 | Backend, Login mit Stalwart-Admin, Metriken, Übersichts-Dashboard | ✅ |
| 2 | Mail-Verlauf pro Nachricht (90 Tage), Live-Logs, Sicherheitsseite | offen |
| 3 | Verwaltung: Konten, Postfächer, Domains, Queue, Exchange, Server-Einstellungen | offen |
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

### 5. Anmelden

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

## Entwicklung

```bash
cd web && npm install && npm run build && cd ..
STALWART_URL=https://mail.klemenz.me VM_URL=http://localhost:8428 COOKIE_SECURE=false go run ./cmd/stalwart-dash
```

Das Backend ist reines Go ohne externe Abhängigkeiten, die Web-GUI React mit esbuild.

## Lizenz

Stalwart wird nicht verändert, das Dashboard nutzt nur dessen offizielle Schnittstellen.
