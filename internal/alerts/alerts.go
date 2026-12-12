// Package alerts prüft regelmäßig Regeln und meldet Probleme per Gotify.
package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kernelguru/stalwart-dash/internal/events"
	"github.com/kernelguru/stalwart-dash/internal/metrics"
	"github.com/kernelguru/stalwart-dash/internal/stalwart"
)

// ---------- Konfiguration ----------

type Rule struct {
	Enabled   bool    `json:"enabled"`
	Threshold float64 `json:"threshold,omitempty"`
}

type Config struct {
	GotifyURL     string          `json:"gotifyUrl"`
	GotifyToken   string          `json:"gotifyToken,omitempty"`
	RemindHours   int             `json:"remindHours"` // 0 = nur bei Zustandswechsel
	NotifyResolve bool            `json:"notifyResolve"`
	Rules         map[string]Rule `json:"rules"`
}

// RuleInfo beschreibt eine Regel für die Oberfläche.
type RuleInfo struct {
	Key       string  `json:"key"`
	Label     string  `json:"label"`
	Hint      string  `json:"hint"`
	Unit      string  `json:"unit,omitempty"` // leer = keine Schwelle
	Default   float64 `json:"default,omitempty"`
	Priority  int     `json:"priority"`
	EventOnly bool    `json:"eventOnly,omitempty"` // meldet einzelne Ereignisse statt Zustände
}

var RuleInfos = []RuleInfo{
	{Key: "stalwartDown", Label: "Stalwart nicht erreichbar", Hint: "Health-Check /healthz/ready schlägt fehl", Priority: 8},
	{Key: "metricsDown", Label: "Metriken fehlen", Hint: "VictoriaMetrics erreicht den Prometheus-Endpoint nicht", Priority: 6},
	{Key: "webhookSilent", Label: "Keine Ereignisse mehr", Hint: "So viele Minuten kein Webhook von Stalwart", Unit: "Minuten", Default: 120, Priority: 5},
	{Key: "queueLength", Label: "Queue zu lang", Hint: "Mehr Nachrichten in der Queue als", Unit: "Nachrichten", Default: 25, Priority: 6},
	{Key: "bounces", Label: "Viele Bounces", Hint: "Unzustellbare Mails pro Stunde über", Unit: "pro Stunde", Default: 5, Priority: 6},
	{Key: "deferred", Label: "Viele verzögerte Zustellungen", Hint: "Vorübergehend fehlgeschlagene Zustellversuche pro Stunde über", Unit: "pro Stunde", Default: 20, Priority: 5},
	{Key: "rejections", Label: "Viele Abweisungen", Hint: "Abgewiesene Mails pro Stunde über", Unit: "pro Stunde", Default: 100, Priority: 4},
	{Key: "authFailed", Label: "Viele fehlgeschlagene Logins", Hint: "Fehlgeschlagene Anmeldungen pro Stunde über", Unit: "pro Stunde", Default: 30, Priority: 6},
	{Key: "ipBanned", Label: "Neue IP-Sperre", Hint: "Stalwart hat eine IP gesperrt", Priority: 5, EventOnly: true},
}

func defaultConfig() Config {
	c := Config{RemindHours: 6, NotifyResolve: true, Rules: map[string]Rule{}}
	for _, r := range RuleInfos {
		c.Rules[r.Key] = Rule{Enabled: true, Threshold: r.Default}
	}
	return c
}

// ---------- Zustand ----------

type RuleState struct {
	Firing   bool      `json:"firing"`
	Since    time.Time `json:"since,omitempty"`
	Value    float64   `json:"value"`
	Detail   string    `json:"detail,omitempty"`
	Notified time.Time `json:"notified,omitempty"`
	Error    string    `json:"error,omitempty"`
}

type HistoryEntry struct {
	Time     time.Time `json:"time"`
	Rule     string    `json:"rule"`
	Title    string    `json:"title"`
	Message  string    `json:"message"`
	Resolved bool      `json:"resolved,omitempty"`
	Sent     bool      `json:"sent"`
	Error    string    `json:"error,omitempty"`
}

type persisted struct {
	Config  Config                `json:"config"`
	State   map[string]*RuleState `json:"state"`
	History []HistoryEntry        `json:"history"`
	LastBan time.Time             `json:"lastBan"`
}

// ---------- Wächter ----------

type Deps struct {
	Stalwart  *stalwart.Client
	VM        *metrics.VM
	Events    *events.Service
	Prefix    string
	ScrapeJob string
	PublicURL string
}

type Watcher struct {
	deps    Deps
	path    string
	http    *http.Client
	started time.Time

	mu   sync.Mutex
	data persisted
}

func New(dataDir string, deps Deps, envURL, envToken string) *Watcher {
	w := &Watcher{
		deps:    deps,
		path:    filepath.Join(dataDir, "alerts.json"),
		http:    &http.Client{Timeout: 10 * time.Second},
		started: time.Now(),
	}
	w.data = persisted{Config: defaultConfig(), State: map[string]*RuleState{}}
	if b, err := os.ReadFile(w.path); err == nil {
		if err := json.Unmarshal(b, &w.data); err != nil {
			slog.Error("alerts.json nicht lesbar, verwende Standard", "err", err)
			w.data = persisted{Config: defaultConfig(), State: map[string]*RuleState{}}
		}
	}
	// Neue Regeln (nach einem Update) mit Standardwerten ergänzen.
	if w.data.Config.Rules == nil {
		w.data.Config.Rules = map[string]Rule{}
	}
	for _, r := range RuleInfos {
		if _, ok := w.data.Config.Rules[r.Key]; !ok {
			w.data.Config.Rules[r.Key] = Rule{Enabled: true, Threshold: r.Default}
		}
	}
	if w.data.State == nil {
		w.data.State = map[string]*RuleState{}
	}
	// Werte aus der .env haben Vorrang, wenn in der Oberfläche nichts gesetzt ist.
	if w.data.Config.GotifyURL == "" {
		w.data.Config.GotifyURL = envURL
	}
	if w.data.Config.GotifyToken == "" {
		w.data.Config.GotifyToken = envToken
	}
	if w.data.LastBan.IsZero() {
		w.data.LastBan = time.Now()
	}
	return w
}

func (w *Watcher) Run(ctx context.Context) {
	// Erst nach einer Minute starten, damit Metriken und Webhooks ankommen können.
	t := time.NewTimer(time.Minute)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.check(ctx)
			t.Reset(time.Minute)
		}
	}
}

type result struct {
	firing bool
	value  float64
	detail string
	err    error
}

func (w *Watcher) evaluate(ctx context.Context, cfg Config) map[string]result {
	res := map[string]result{}
	p := w.deps.Prefix
	scalar := func(q string) (float64, error) {
		v, _, err := w.deps.VM.Scalar(ctx, q)
		return v, err
	}
	threshold := func(key, query string) {
		r := cfg.Rules[key]
		if !r.Enabled {
			return
		}
		v, err := scalar(query)
		res[key] = result{firing: err == nil && v > r.Threshold, value: v, err: err}
	}

	if cfg.Rules["stalwartDown"].Enabled {
		err := w.deps.Stalwart.Ready(ctx)
		r := result{firing: err != nil}
		if err != nil {
			r.detail = err.Error()
		}
		res["stalwartDown"] = r
	}
	if cfg.Rules["metricsDown"].Enabled {
		v, ok, err := w.deps.VM.Scalar(ctx, fmt.Sprintf(`max(up{job=%q})`, w.deps.ScrapeJob))
		r := result{value: v}
		switch {
		case err != nil:
			r.firing, r.detail = true, "VictoriaMetrics nicht erreichbar: "+err.Error()
		case !ok || v < 1:
			r.firing, r.detail = true, "Prometheus-Endpoint von Stalwart antwortet nicht"
		}
		res["metricsDown"] = r
	}
	if rule := cfg.Rules["webhookSilent"]; rule.Enabled && w.deps.Events.HasSecret() {
		last := w.deps.Events.Stats().LastAt
		if last.IsZero() {
			last = w.started
		}
		mins := time.Since(last).Minutes()
		res["webhookSilent"] = result{firing: mins > rule.Threshold, value: mins}
	}
	threshold("queueLength", fmt.Sprintf("sum(last_over_time(%squeue_messages[10m])) or vector(0)", p))
	threshold("bounces", fmt.Sprintf("sum(increase(%sdelivery_dsn_perm_fail_total[1h])) or vector(0)", p))
	threshold("deferred", fmt.Sprintf("sum(increase(%sdelivery_failed_total[1h])) or vector(0)", p))
	// Fehl-Logins: aus den Ereignissen zählen, weil die Metrik auth_failed_total
	// auch Auth-Challenges (401 vor dem Login) enthält. Ohne Webhook bleibt die Metrik.
	if r := cfg.Rules["authFailed"]; r.Enabled && w.deps.Events.HasSecret() {
		now := time.Now()
		counts, err := w.deps.Events.CountByEvent(ctx, now.Add(-time.Hour), now, []string{"auth.failed"})
		v := counts["auth.failed"]
		res["authFailed"] = result{firing: err == nil && v > r.Threshold, value: v, err: err}
	} else {
		threshold("authFailed", fmt.Sprintf("sum(increase(%sauth_failed_total[1h])) or vector(0)", p))
	}
	threshold("rejections", fmt.Sprintf(`sum(increase({__name__=~"%s(smtp_relay_not_allowed|smtp_mailbox_does_not_exist|smtp_too_many_invalid_rcpt|smtp_mail_from_unauthorized|smtp_mail_from_unauthenticated|smtp_message_too_large|security_ip_blocked)_total"}[1h])) or vector(0)`, p))
	return res
}

func (w *Watcher) check(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	w.mu.Lock()
	cfg := w.data.Config
	w.mu.Unlock()

	res := w.evaluate(ctx, cfg)
	bans := w.newBans(ctx, cfg)

	now := time.Now()
	type msg struct {
		rule, title, body string
		prio              int
		resolved          bool
	}
	var out []msg

	w.mu.Lock()
	for _, info := range RuleInfos {
		if info.EventOnly {
			continue
		}
		st := w.data.State[info.Key]
		if st == nil {
			st = &RuleState{}
			w.data.State[info.Key] = st
		}
		r, ok := res[info.Key]
		if !ok { // Regel aus
			*st = RuleState{}
			continue
		}
		st.Value, st.Detail = r.value, r.detail
		st.Error = ""
		if r.err != nil {
			st.Error = r.err.Error()
			continue // Messfehler nicht als Alarm werten
		}
		switch {
		case r.firing && !st.Firing:
			st.Firing, st.Since, st.Notified = true, now, now
			out = append(out, msg{info.Key, "⚠️ " + info.Label, describe(info, cfg.Rules[info.Key], r), info.Priority, false})
		case r.firing && cfg.RemindHours > 0 && now.Sub(st.Notified) >= time.Duration(cfg.RemindHours)*time.Hour:
			st.Notified = now
			out = append(out, msg{info.Key, "⏰ Weiterhin: " + info.Label, describe(info, cfg.Rules[info.Key], r) +
				fmt.Sprintf("\n\nBesteht seit %s.", st.Since.Local().Format("02.01. 15:04")), info.Priority, false})
		case !r.firing && st.Firing:
			dur := now.Sub(st.Since).Round(time.Minute)
			st.Firing, st.Since = false, time.Time{}
			if cfg.NotifyResolve {
				out = append(out, msg{info.Key, "✅ Wieder in Ordnung: " + info.Label, fmt.Sprintf("Das Problem bestand %s.", germanDuration(dur)), 3, true})
			}
		}
	}
	if len(bans) > 0 {
		out = append(out, msg{"ipBanned", "🚫 Neue IP-Sperre", strings.Join(bans, "\n"), 5, false})
	}
	w.mu.Unlock()

	for _, m := range out {
		w.notify(ctx, m.rule, m.title, m.body, m.prio, m.resolved)
	}
	w.save()
}

func describe(info RuleInfo, rule Rule, r result) string {
	if r.detail != "" {
		return r.detail
	}
	if info.Unit == "" {
		return info.Hint
	}
	return fmt.Sprintf("%s: aktuell %.0f %s (Schwelle %.0f).", info.Label, r.value, info.Unit, rule.Threshold)
}

// newBans liefert neue IP-Sperren seit der letzten Prüfung.
func (w *Watcher) newBans(ctx context.Context, cfg Config) []string {
	if !cfg.Rules["ipBanned"].Enabled {
		return nil
	}
	w.mu.Lock()
	since := w.data.LastBan
	w.mu.Unlock()
	evs, err := w.deps.Events.BansSince(ctx, since)
	if err != nil || len(evs) == 0 {
		return nil
	}
	labels := map[string]string{
		"security.authentication-ban": "zu viele Fehl-Logins",
		"security.abuse-ban":          "Missbrauch",
		"security.scan-ban":           "Port-/Protokoll-Scan",
		"security.loiter-ban":         "hängende Verbindungen",
	}
	var lines []string
	latest := since
	for _, e := range evs {
		t := e.Time()
		if !t.After(since) {
			continue
		}
		if t.After(latest) {
			latest = t
		}
		ip := e[events.FClientIP]
		if ip == "" {
			ip = "unbekannte IP"
		}
		lines = append(lines, fmt.Sprintf("• **%s** – %s (%s)", ip, labels[e[events.FEvent]], t.Local().Format("15:04")))
	}
	w.mu.Lock()
	w.data.LastBan = latest
	w.mu.Unlock()
	sort.Strings(lines)
	if len(lines) > 10 {
		lines = append(lines[:10], fmt.Sprintf("… und %d weitere", len(lines)-10))
	}
	return lines
}

// ---------- Gotify ----------

func (w *Watcher) send(ctx context.Context, cfg Config, title, body string, prio int) error {
	if cfg.GotifyURL == "" || cfg.GotifyToken == "" {
		return fmt.Errorf("Gotify ist nicht eingerichtet")
	}
	extras := map[string]any{
		"client::display": map[string]any{"contentType": "text/markdown"},
	}
	if w.deps.PublicURL != "" {
		extras["client::notification"] = map[string]any{"click": map[string]any{"url": w.deps.PublicURL}}
	}
	payload, _ := json.Marshal(map[string]any{"title": title, "message": body, "priority": prio, "extras": extras})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.GotifyURL, "/")+"/message", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Gotify-Key", cfg.GotifyToken)
	resp, err := w.http.Do(req)
	if err != nil {
		return fmt.Errorf("Gotify nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("Gotify HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (w *Watcher) notify(ctx context.Context, rule, title, body string, prio int, resolved bool) {
	w.mu.Lock()
	cfg := w.data.Config
	w.mu.Unlock()
	err := w.send(ctx, cfg, title, body, prio)
	h := HistoryEntry{Time: time.Now().UTC(), Rule: rule, Title: title, Message: body, Resolved: resolved, Sent: err == nil}
	if err != nil {
		h.Error = err.Error()
		slog.Warn("alarm nicht gesendet", "rule", rule, "err", err)
	} else {
		slog.Info("alarm gesendet", "rule", rule, "title", title)
	}
	w.mu.Lock()
	w.data.History = append([]HistoryEntry{h}, w.data.History...)
	if len(w.data.History) > 100 {
		w.data.History = w.data.History[:100]
	}
	w.mu.Unlock()
}

// Test schickt eine Testnachricht.
func (w *Watcher) Test(ctx context.Context) error {
	w.mu.Lock()
	cfg := w.data.Config
	w.mu.Unlock()
	return w.send(ctx, cfg, "🔔 Test von Stalwart Dash", "Wenn du das liest, kommen Alarme an.", 5)
}

// ---------- API-Sicht ----------

type View struct {
	Config      Config                `json:"config"`
	TokenSet    bool                  `json:"tokenSet"`
	Rules       []RuleInfo            `json:"rules"`
	State       map[string]*RuleState `json:"state"`
	History     []HistoryEntry        `json:"history"`
	Persistence string                `json:"persistence,omitempty"`
}

func (w *Watcher) View() View {
	w.mu.Lock()
	defer w.mu.Unlock()
	cfg := w.data.Config
	tokenSet := cfg.GotifyToken != ""
	cfg.GotifyToken = ""
	st := map[string]*RuleState{}
	for k, v := range w.data.State {
		c := *v
		st[k] = &c
	}
	v := View{Config: cfg, TokenSet: tokenSet, Rules: RuleInfos, State: st, History: append([]HistoryEntry{}, w.data.History...)}
	if err := w.writable(); err != nil {
		v.Persistence = err.Error()
	}
	return v
}

// Update übernimmt neue Einstellungen. Ein leeres Token lässt das alte stehen.
func (w *Watcher) Update(c Config) error {
	for k, r := range c.Rules {
		if r.Threshold < 0 {
			return fmt.Errorf("Schwelle für %s darf nicht negativ sein", k)
		}
	}
	if c.RemindHours < 0 || c.RemindHours > 168 {
		return fmt.Errorf("Erinnerung: 0 bis 168 Stunden")
	}
	if c.GotifyURL != "" && !strings.HasPrefix(c.GotifyURL, "http") {
		return fmt.Errorf("Gotify-URL muss mit http:// oder https:// beginnen")
	}
	w.mu.Lock()
	if c.GotifyToken == "" {
		c.GotifyToken = w.data.Config.GotifyToken
	}
	merged := defaultConfig().Rules
	for k, r := range c.Rules {
		if _, ok := merged[k]; ok {
			merged[k] = r
		}
	}
	c.Rules = merged
	w.data.Config = c
	w.mu.Unlock()
	return w.save()
}

func (w *Watcher) writable() error {
	dir := filepath.Dir(w.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("Datenordner %s nicht beschreibbar – Volume für /data fehlt?", dir)
	}
	return nil
}

func (w *Watcher) save() error {
	if err := w.writable(); err != nil {
		return err
	}
	w.mu.Lock()
	b, err := json.MarshalIndent(w.data, "", "  ")
	w.mu.Unlock()
	if err != nil {
		return err
	}
	tmp := w.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("Einstellungen nicht gespeichert: %w", err)
	}
	return os.Rename(tmp, w.path)
}

func germanDuration(d time.Duration) string {
	m := int(d.Minutes())
	switch {
	case m < 1:
		return "weniger als eine Minute"
	case m < 60:
		return fmt.Sprintf("%d Min.", m)
	case m < 48*60:
		return fmt.Sprintf("%d Std. %d Min.", m/60, m%60)
	default:
		return fmt.Sprintf("%d Tage", m/(24*60))
	}
}
