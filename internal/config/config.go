// Package config liest die Konfiguration aus Umgebungsvariablen.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr       string        // Adresse, auf der das Dashboard lauscht
	StalwartURL      string        // Basis-URL von Stalwart, z. B. https://mail.klemenz.me
	StalwartInsecure bool          // TLS-Zertifikat von Stalwart nicht prüfen (nur für interne Self-Signed-Setups)
	VMURL            string        // VictoriaMetrics, z. B. http://victoriametrics:8428
	VLURL            string        // VictoriaLogs, z. B. http://victorialogs:9428
	WebhookSecret    string        // HMAC-Schlüssel für die Stalwart-Webhooks
	DataDir          string        // Ablage für Alarm-Einstellungen
	GotifyURL        string        // Vorgabe für Gotify, in der Oberfläche änderbar
	GotifyToken      string        // App-Token von Gotify
	PublicURL        string        // Adresse des Dashboards für Links in Alarmen
	MetricPrefix     string        // Präfix der Stalwart-Metriken, Standard "stalwart_"
	ScrapeJob        string        // job-Label des Scrapes in VictoriaMetrics
	SessionTTL       time.Duration // Gültigkeit einer Anmeldung
	CookieSecure     bool          // Cookie nur über HTTPS senden (hinter Caddy: true)
	TrustProxy       bool          // X-Forwarded-For von Caddy für die Client-IP verwenden
	ProxyIPs         []string      // IPs des Reverse-Proxys vor Stalwart, z. B. 172.30.0.4
	ProxyName        string        // Anzeigename des Proxys, z. B. "Caddy"
}

func Load() (*Config, error) {
	c := &Config{
		ListenAddr:       env("LISTEN_ADDR", ":8080"),
		StalwartURL:      strings.TrimRight(env("STALWART_URL", ""), "/"),
		StalwartInsecure: envBool("STALWART_INSECURE_TLS", false),
		VMURL:            strings.TrimRight(env("VM_URL", "http://victoriametrics:8428"), "/"),
		VLURL:            strings.TrimRight(env("VL_URL", "http://victorialogs:9428"), "/"),
		WebhookSecret:    env("WEBHOOK_SECRET", ""),
		DataDir:          env("DATA_DIR", "/data"),
		GotifyURL:        strings.TrimRight(env("GOTIFY_URL", ""), "/"),
		GotifyToken:      env("GOTIFY_TOKEN", ""),
		PublicURL:        strings.TrimRight(env("PUBLIC_URL", ""), "/"),
		MetricPrefix:     env("METRIC_PREFIX", "stalwart_"),
		ScrapeJob:        env("SCRAPE_JOB", "stalwart"),
		CookieSecure:     envBool("COOKIE_SECURE", true),
		TrustProxy:       envBool("TRUST_PROXY", true),
		ProxyIPs:         envList("PROXY_IPS"),
		ProxyName:        env("PROXY_NAME", "Proxy"),
	}
	ttl, err := time.ParseDuration(env("SESSION_TTL", "12h"))
	if err != nil {
		return nil, fmt.Errorf("SESSION_TTL ungültig: %w", err)
	}
	c.SessionTTL = ttl
	if c.StalwartURL == "" {
		return nil, fmt.Errorf("STALWART_URL muss gesetzt sein (z. B. https://mail.klemenz.me)")
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envList(key string) []string {
	var out []string
	for _, v := range strings.Split(env(key, ""), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func envBool(key string, def bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
