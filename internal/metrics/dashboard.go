package metrics

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Dashboard baut aus den Stalwart-Metriken die Kennzahlen für die Übersicht.
// Metriknamen laut https://stalw.art/docs/ref/metrics (Stalwart 1.2).
type Dashboard struct {
	vm     *VM
	prefix string
	job    string
}

func NewDashboard(vm *VM, prefix, job string) *Dashboard {
	return &Dashboard{vm: vm, prefix: prefix, job: job}
}

// Ablehnungen bei der SMTP-Annahme. Stalwart hat keinen Sammelzähler, daher
// werden die einzelnen Gründe addiert.
var rejectMetrics = []string{
	"smtp_relay_not_allowed_total",
	"smtp_mailbox_does_not_exist_total",
	"smtp_too_many_invalid_rcpt_total",
	"smtp_rcpt_to_missing_total",
	"smtp_mail_from_unauthorized_total",
	"smtp_mail_from_unauthenticated_total",
	"smtp_mail_from_missing_total",
	"smtp_message_too_large_total",
	"smtp_message_parse_failed_total",
	"security_ip_blocked_total",
}

// Series sind die Verläufe für das Hauptdiagramm.
var seriesDefs = []struct{ Key, Label, Metric string }{
	{"received", "Empfangen", "message_ingest_ham_total"},
	{"spam", "Spam", "message_ingest_spam_total"},
	{"rejected", "Abgewiesen", ""}, // Summe aus rejectMetrics
	{"delivered", "Versendet", "delivery_delivered_total"},
	{"failed", "Unzustellbar", "delivery_dsn_perm_fail_total"},
}

func (d *Dashboard) sel(metric string) string {
	if metric == "" {
		names := make([]string, len(rejectMetrics))
		for i, m := range rejectMetrics {
			names[i] = d.prefix + m
		}
		return fmt.Sprintf(`{__name__=~"%s"}`, strings.Join(names, "|"))
	}
	if strings.Contains(metric, "(") { // Alternativen als Regex
		return fmt.Sprintf(`{__name__=~"%s%s"}`, d.prefix, metric)
	}
	return d.prefix + metric
}

func (d *Dashboard) increase(metric, window, offset string) string {
	q := fmt.Sprintf("sum(increase(%s[%s]", d.sel(metric), window)
	if offset != "" {
		q += " offset " + offset
	}
	return q + ")) or vector(0)"
}

func (d *Dashboard) gauge(metric string) string {
	return fmt.Sprintf("sum(last_over_time(%s[10m]))", d.prefix+metric)
}

type Card struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Value    float64  `json:"value"`
	Previous *float64 `json:"previous,omitempty"` // Vortag, für Trend
	Unit     string   `json:"unit,omitempty"`
	Present  bool     `json:"present"` // false = Metrik (noch) nicht vorhanden
}

type Overview struct {
	GeneratedAt time.Time `json:"generatedAt"`
	ScrapeUp    *bool     `json:"scrapeUp"`
	Traffic     []Card    `json:"traffic"`
	Live        []Card    `json:"live"`
	Security    []Card    `json:"security"`
	MailAuth    []Card    `json:"mailAuth"`
	Reject      []Card    `json:"rejectReasons"`
	Errors      []string  `json:"errors,omitempty"`
}

type q struct {
	card  *Card
	query string
	prev  string
}

func (d *Dashboard) Overview(ctx context.Context) *Overview {
	o := &Overview{GeneratedAt: time.Now().UTC()}
	var jobs []q

	// Verkehr der letzten 24 h, mit Vergleich zum Vortag.
	for _, s := range seriesDefs {
		o.Traffic = append(o.Traffic, Card{Key: s.Key, Label: s.Label})
	}
	o.Live = []Card{
		{Key: "queue", Label: "In der Queue"},
		{Key: "smtp", Label: "SMTP-Verbindungen"},
		{Key: "imap", Label: "IMAP-Verbindungen"},
		{Key: "users", Label: "Benutzer"},
		{Key: "domains", Label: "Domains"},
		{Key: "memory", Label: "RAM Stalwart", Unit: "bytes"},
	}
	o.Security = []Card{
		{Key: "authFailed", Label: "Fehlgeschlagene Logins"},
		{Key: "authOk", Label: "Erfolgreiche Logins"},
		{Key: "ipBlocked", Label: "Geblockte IPs"},
		{Key: "bans", Label: "Auth-Sperren"},
		{Key: "unauthorized", Label: "Unberechtigte Zugriffe"},
		{Key: "rateLimit", Label: "Ratenlimit erreicht"},
	}
	o.MailAuth = []Card{
		{Key: "dmarcPass", Label: "DMARC bestanden"},
		{Key: "dmarcFail", Label: "DMARC fehlgeschlagen"},
		{Key: "dkimPass", Label: "DKIM bestanden"},
		{Key: "dkimFail", Label: "DKIM fehlgeschlagen"},
		{Key: "spfPass", Label: "SPF bestanden"},
		{Key: "spfFail", Label: "SPF fehlgeschlagen"},
	}
	reasonLabels := map[string]string{
		"smtp_relay_not_allowed_total":         "Relay nicht erlaubt",
		"smtp_mailbox_does_not_exist_total":    "Postfach existiert nicht",
		"smtp_too_many_invalid_rcpt_total":     "Zu viele ungültige Empfänger",
		"smtp_rcpt_to_missing_total":           "Empfänger fehlt",
		"smtp_mail_from_unauthorized_total":    "Absender nicht erlaubt",
		"smtp_mail_from_unauthenticated_total": "Absender nicht angemeldet",
		"smtp_mail_from_missing_total":         "Absender fehlt",
		"smtp_message_too_large_total":         "Nachricht zu groß",
		"smtp_message_parse_failed_total":      "Nachricht fehlerhaft",
		"security_ip_blocked_total":            "IP geblockt",
	}
	for _, m := range rejectMetrics {
		o.Reject = append(o.Reject, Card{Key: m, Label: reasonLabels[m]})
	}

	for i, s := range seriesDefs {
		jobs = append(jobs, q{&o.Traffic[i], d.increase(s.Metric, "24h", ""), d.increase(s.Metric, "24h", "24h")})
	}
	liveQ := []string{
		d.gauge("queue_messages"),
		d.gauge("smtp_active_connections"),
		d.gauge("imap_active_connections"),
		d.gauge("users"),
		d.gauge("domains"),
		d.gauge("server_memory_bytes"),
	}
	for i := range o.Live {
		jobs = append(jobs, q{&o.Live[i], liveQ[i], ""})
	}
	// Namen wie von Stalwart 1.2 exportiert (Metriken erscheinen erst nach dem ersten Ereignis).
	secM := []string{"auth_failed_total", "auth_success_total", "security_ip_blocked_total",
		"(security_authentication_ban|security_abuse_ban|security_scan_ban|security_loiter_ban)_total",
		"(security_unauthorized|security_ip_unauthorized)_total",
		"(smtp_rate_limit_exceeded|smtp_concurrency_limit_exceeded|queue_rate_limit_exceeded)_total"}
	for i := range o.Security {
		jobs = append(jobs, q{&o.Security[i], d.increase(secM[i], "24h", ""), d.increase(secM[i], "24h", "24h")})
	}
	// SPF: Name in der Doku nicht eindeutig, daher beide möglichen Varianten.
	authM := []string{
		"(smtp_dmarc_pass|dmarc_pass)_total", "(smtp_dmarc_fail|dmarc_fail)_total",
		"(smtp_dkim_pass|dkim_pass)_total", "(smtp_dkim_fail|dkim_fail)_total",
		"(smtp_spf_from_pass|spf_pass)_total", "(smtp_spf_from_fail|spf_fail)_total"}
	for i := range o.MailAuth {
		jobs = append(jobs, q{&o.MailAuth[i], d.increase(authM[i], "24h", ""), ""})
	}
	for i, m := range rejectMetrics {
		jobs = append(jobs, q{&o.Reject[i], d.increase(m, "24h", ""), ""})
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	sem := make(chan struct{}, 8)
	for _, j := range jobs {
		wg.Add(1)
		go func(j q) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			v, ok, err := d.vm.Scalar(ctx, j.query)
			if err != nil {
				mu.Lock()
				o.Errors = appendUnique(o.Errors, err.Error())
				mu.Unlock()
				return
			}
			j.card.Value, j.card.Present = v, ok
			if j.prev != "" {
				if pv, _, err := d.vm.Scalar(ctx, j.prev); err == nil {
					j.card.Previous = &pv
				}
			}
		}(j)
	}
	// Scrape-Status: up == 1, wenn VictoriaMetrics Stalwart zuletzt erreicht hat.
	wg.Add(1)
	go func() {
		defer wg.Done()
		v, ok, err := d.vm.Scalar(ctx, fmt.Sprintf(`max(up{job=%q})`, d.job))
		if err == nil && ok {
			up := v >= 1
			mu.Lock()
			o.ScrapeUp = &up
			mu.Unlock()
		}
	}()
	wg.Wait()
	return o
}

// Ranges für das Hauptdiagramm.
var Ranges = map[string]struct{ Span, Step time.Duration }{
	"24h": {24 * time.Hour, time.Hour},
	"7d":  {7 * 24 * time.Hour, 6 * time.Hour},
	"30d": {30 * 24 * time.Hour, 24 * time.Hour},
	"90d": {90 * 24 * time.Hour, 24 * time.Hour},
}

type Series struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Points []Point `json:"points"`
}

type Timeseries struct {
	Range  string   `json:"range"`
	Step   int64    `json:"step"`
	Series []Series `json:"series"`
}

func (d *Dashboard) Timeseries(ctx context.Context, rng string) (*Timeseries, error) {
	r, ok := Ranges[rng]
	if !ok {
		return nil, fmt.Errorf("unbekannter Zeitraum %q", rng)
	}
	end := time.Now().Truncate(r.Step).Add(r.Step)
	start := end.Add(-r.Span)
	stepStr := fmt.Sprintf("%ds", int64(r.Step.Seconds()))
	out := &Timeseries{Range: rng, Step: int64(r.Step.Seconds()), Series: make([]Series, len(seriesDefs))}
	var wg sync.WaitGroup
	errs := make([]error, len(seriesDefs))
	for i, s := range seriesDefs {
		wg.Add(1)
		go func(i int, key, label, metric string) {
			defer wg.Done()
			pts, err := d.vm.Range(ctx, d.increase(metric, stepStr, ""), start, end, r.Step)
			out.Series[i] = Series{Key: key, Label: label, Points: pts}
			errs[i] = err
		}(i, s.Key, s.Label, s.Metric)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}
