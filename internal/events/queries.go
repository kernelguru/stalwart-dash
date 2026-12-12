package events

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- Mail-Verlauf ----------

// Ereignisse, die einen Eintrag im Mail-Verlauf erzeugen.
var (
	queuedTypes = []string{
		"queue.message-queued", "queue.authenticated-message-queued",
		"queue.dsn-queued", "queue.report-queued",
	}
	rejectTypes = map[string]string{
		"smtp.mailbox-does-not-exist":    "Postfach existiert nicht",
		"smtp.relay-not-allowed":         "Relay nicht erlaubt",
		"smtp.rcpt-to-greylisted":        "Greylisting",
		"smtp.too-many-recipients":       "Zu viele Empfänger",
		"smtp.too-many-invalid-rcpt":     "Zu viele ungültige Empfänger",
		"smtp.message-too-large":         "Nachricht zu groß",
		"smtp.message-parse-failed":      "Nachricht fehlerhaft",
		"smtp.loop-detected":             "Mail-Schleife erkannt",
		"smtp.mail-from-unauthenticated": "Absender nicht angemeldet",
		"smtp.mail-from-unauthorized":    "Absender nicht erlaubt",
		"smtp.mail-from-not-allowed":     "Absender nicht erlaubt",
	}
	statusTypes = []string{
		"delivery.delivered", "delivery.failed", "delivery.completed",
		"delivery.rcpt-to-rejected", "delivery.message-rejected", "delivery.mail-from-rejected",
		"delivery.dsn-perm-fail", "delivery.dsn-temp-fail", "delivery.double-bounce",
		"queue.rescheduled", "message-ingest.ham", "message-ingest.spam",
		"message-ingest.duplicate", "message-ingest.error",
	}
	sessionTypes = []string{"smtp.connection-start", "smtp.ehlo", "smtp.mail-from", "smtp.rcpt-to"}
)

type Mail struct {
	ID         string    `json:"id"`
	Time       time.Time `json:"time"`
	Direction  string    `json:"direction"` // in, out, system
	From       string    `json:"from"`
	To         string    `json:"to"`
	Size       string    `json:"size,omitempty"`
	RemoteIP   string    `json:"remoteIp,omitempty"`
	Helo       string    `json:"helo,omitempty"`
	Status     string    `json:"status"` // delivered, inbox, spam, rejected, bounced, deferred, queued
	StatusText string    `json:"statusText"`
	Detail     string    `json:"detail,omitempty"`
	QueueID    string    `json:"queueId,omitempty"`
	SpanID     string    `json:"spanId,omitempty"`
}

type MailFilter struct {
	Range     time.Duration
	Before    time.Time // Seitenweise laden: nur Einträge davor
	Text      string
	Direction string
	Status    string
	Limit     int
}

type MailPage struct {
	Mails   []Mail    `json:"mails"`
	HasMore bool      `json:"hasMore"`
	Next    time.Time `json:"next,omitempty"`
}

func (s *Service) Mails(ctx context.Context, f MailFilter) (*MailPage, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	end := time.Now().Add(time.Minute)
	if !f.Before.IsZero() {
		end = f.Before
	}
	start := time.Now().Add(-f.Range)

	entryTypes := append([]string{}, queuedTypes...)
	for t := range rejectTypes {
		entryTypes = append(entryTypes, t)
	}
	sort.Strings(entryTypes)
	switch f.Direction {
	case "out":
		entryTypes = []string{"queue.authenticated-message-queued"}
	case "system":
		entryTypes = []string{"queue.dsn-queued", "queue.report-queued"}
	case "in":
		entryTypes = entryTypes[:0]
		entryTypes = append(entryTypes, "queue.message-queued")
		for t := range rejectTypes {
			entryTypes = append(entryTypes, t)
		}
	}
	if f.Status == "rejected" {
		entryTypes = entryTypes[:0]
		for t := range rejectTypes {
			entryTypes = append(entryTypes, t)
		}
	}

	// Bei Statusfilter mehr holen, weil erst nach dem Zusammenführen gefiltert wird.
	fetch := f.Limit + 1
	if f.Status != "" && f.Status != "rejected" {
		fetch = 500
	}
	q := join(timeRange(start, end), inFilter(FEvent, entryTypes), textFilter(f.Text)) + " | sort by (_time) desc"
	entries, err := s.query(ctx, q, fetch)
	if err != nil {
		return nil, err
	}

	mails := make([]Mail, 0, len(entries))
	var queueIDs, spanIDs []string
	for _, e := range entries {
		m := Mail{
			ID:       firstNonEmpty(e["queueId"], e[FEventID], e[FTime]),
			Time:     e.Time(),
			From:     e["from"],
			To:       e["to"],
			Size:     e["size"],
			RemoteIP: e[FClientIP],
			QueueID:  e["queueId"],
			SpanID:   e["spanId"],
		}
		switch e[FEvent] {
		case "queue.authenticated-message-queued":
			m.Direction, m.Status, m.StatusText = "out", "queued", "In der Queue"
		case "queue.message-queued":
			m.Direction, m.Status, m.StatusText = "in", "queued", "Angenommen"
		case "queue.dsn-queued", "queue.report-queued":
			m.Direction, m.Status, m.StatusText = "system", "queued", "In der Queue"
			if e[FEvent] == "queue.dsn-queued" {
				m.Detail = "Zustellbericht (DSN)"
			} else {
				m.Detail = "Report"
			}
		default:
			m.Direction, m.Status, m.StatusText = "in", "rejected", "Abgewiesen"
			m.Detail = rejectTypes[e[FEvent]]
			m.ID = "r-" + firstNonEmpty(e[FEventID], e[FTime]+e["spanId"])
		}
		if m.QueueID != "" {
			queueIDs = append(queueIDs, m.QueueID)
		}
		if m.SpanID != "" {
			spanIDs = append(spanIDs, m.SpanID)
		}
		mails = append(mails, m)
	}

	// Status und Sitzungsdaten in zwei weiteren Abfragen nachladen.
	var wg sync.WaitGroup
	var statusEv, sessionEv []Event
	var err1, err2 error
	if len(queueIDs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := join(timeRange(start, time.Now().Add(time.Minute)), inFilter("queueId", uniq(queueIDs)), inFilter(FEvent, statusTypes)) + " | sort by (_time) asc"
			statusEv, err1 = s.query(ctx, q, 10000)
		}()
	}
	if len(spanIDs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := join(timeRange(start.Add(-time.Hour), end), inFilter("spanId", uniq(spanIDs)), inFilter(FEvent, sessionTypes))
			sessionEv, err2 = s.query(ctx, q, 10000)
		}()
	}
	wg.Wait()
	if err1 != nil {
		return nil, err1
	}
	if err2 != nil {
		return nil, err2
	}

	byQueue := map[string][]Event{}
	for _, e := range statusEv {
		byQueue[e["queueId"]] = append(byQueue[e["queueId"]], e)
	}
	bySpan := map[string][]Event{}
	for _, e := range sessionEv {
		bySpan[e["spanId"]] = append(bySpan[e["spanId"]], e)
	}

	out := mails[:0]
	for _, m := range mails {
		for _, e := range bySpan[m.SpanID] {
			switch e[FEvent] {
			case "smtp.mail-from":
				if m.From == "" {
					m.From = e["from"]
				}
			case "smtp.rcpt-to":
				if m.To == "" {
					m.To = e["to"]
				}
			case "smtp.ehlo":
				m.Helo = firstNonEmpty(e["domain"], e["hostname"])
			case "smtp.connection-start":
				if m.RemoteIP == "" {
					m.RemoteIP = e[FClientIP]
				}
			}
		}
		if m.QueueID != "" {
			applyStatus(&m, byQueue[m.QueueID])
		}
		if f.Status != "" && f.Status != "rejected" && !statusMatches(m.Status, f.Status) {
			continue
		}
		out = append(out, m)
	}

	page := &MailPage{Mails: out}
	if len(out) > f.Limit {
		page.Mails = out[:f.Limit]
	}
	if len(entries) >= fetch || len(out) > f.Limit {
		page.HasMore = true
		page.Next = page.Mails[len(page.Mails)-1].Time
	}
	return page, nil
}

func statusMatches(status, filter string) bool {
	switch filter {
	case "delivered":
		return status == "delivered" || status == "inbox"
	case "failed":
		return status == "bounced"
	default:
		return status == filter
	}
}

// applyStatus leitet den Endstatus aus den Zustell-Ereignissen ab (älteste zuerst).
func applyStatus(m *Mail, evs []Event) {
	var delivered, inbox, spam, bounced, deferred bool
	var host, reason string
	for _, e := range evs {
		switch e[FEvent] {
		case "delivery.delivered":
			delivered = true
			host = firstNonEmpty(e["hostname"], e["domain"], host)
		case "message-ingest.ham":
			inbox = true
		case "message-ingest.spam":
			spam = true
		case "delivery.dsn-perm-fail", "delivery.double-bounce", "delivery.rcpt-to-rejected",
			"delivery.message-rejected", "delivery.mail-from-rejected", "message-ingest.error":
			bounced = true
			reason = firstNonEmpty(e["details"], e["reason"], e["code"], reason)
		case "delivery.failed", "delivery.dsn-temp-fail", "queue.rescheduled":
			deferred = true
			reason = firstNonEmpty(e["details"], e["reason"], reason)
		}
	}
	switch {
	case spam:
		m.Status, m.StatusText = "spam", "Im Spam-Ordner"
	case inbox:
		m.Status, m.StatusText = "inbox", "Im Postfach"
	case delivered && !bounced:
		m.Status, m.StatusText = "delivered", "Zugestellt"
		if host != "" {
			m.Detail = "an " + host
		}
	case bounced:
		m.Status, m.StatusText = "bounced", "Unzustellbar"
		m.Detail = reason
	case deferred:
		m.Status, m.StatusText = "deferred", "Wird erneut versucht"
		m.Detail = reason
	}
}

// MailDetail liefert alle Ereignisse zu einer Mail (Queue und SMTP-Sitzung).
func (s *Service) MailDetail(ctx context.Context, queueID, spanID string, around time.Time) ([]Event, error) {
	var or []string
	if queueID != "" {
		or = append(or, exact("queueId", queueID))
	}
	if spanID != "" {
		or = append(or, exact("spanId", spanID))
	}
	if len(or) == 0 {
		return nil, fmt.Errorf("queueId oder spanId fehlt")
	}
	if around.IsZero() {
		around = time.Now()
	}
	q := join(timeRange(around.Add(-2*time.Hour), around.Add(7*24*time.Hour)), "("+strings.Join(or, " OR ")+")") + " | sort by (_time) asc"
	return s.query(ctx, q, 2000)
}

// ---------- Logs ----------

type LogFilter struct {
	Range  time.Duration
	Before time.Time
	Text   string
	Groups []string
	Limit  int
	// HideChallenges blendet Auth-Challenges (401 vor dem Login) aus.
	HideChallenges bool
}

func (s *Service) Search(ctx context.Context, f LogFilter) ([]Event, error) {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	end := time.Now().Add(time.Minute)
	if !f.Before.IsZero() {
		end = f.Before
	}
	var group string
	if len(f.Groups) > 0 {
		group = inFilter(FGroup, f.Groups)
	}
	var hide string
	if f.HideChallenges {
		hide = notChallenge
	}
	q := join(timeRange(time.Now().Add(-f.Range), end), group, textFilter(f.Text), hide) + " | sort by (_time) desc"
	return s.query(ctx, q, f.Limit)
}

// ---------- Sicherheit ----------

type Count struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
	Proxy string `json:"proxy,omitempty"` // gesetzt, wenn Key die IP des Reverse-Proxys ist
}

type Security struct {
	TopIPs        []Count  `json:"topIps"`
	TopAccounts   []Count  `json:"topAccounts"`
	FailedDomains []Count  `json:"failedDomains"`
	Bans          []Event  `json:"bans"`
	Errors        []string `json:"errors,omitempty"`
}

var banTypes = []string{
	"security.authentication-ban", "security.abuse-ban", "security.scan-ban", "security.loiter-ban",
	"security.ip-blocked", "security.ip-unauthorized", "security.unauthorized", "auth.too-many-attempts",
}

func (s *Service) Security(ctx context.Context, rng time.Duration) *Security {
	tr := timeRange(time.Now().Add(-rng), time.Now().Add(time.Minute))
	out := &Security{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	fail := func(err error) {
		mu.Lock()
		out.Errors = append(out.Errors, err.Error())
		mu.Unlock()
	}
	stats := func(dst *[]Count, filter, field string) {
		defer wg.Done()
		q := join(tr, filter, field+":*") + fmt.Sprintf(" | stats by (%s) count() hits | sort by (hits) desc | limit 15", field)
		rows, err := s.query(ctx, q, 0)
		if err != nil {
			fail(err)
			return
		}
		res := []Count{}
		for _, r := range rows {
			n, _ := strconv.ParseInt(r["hits"], 10, 64)
			if r[field] != "" {
				c := Count{Key: r[field], Count: n}
				if field == FClientIP && s.Class.IsProxy(c.Key) {
					c.Proxy = s.Class.ProxyName()
				}
				res = append(res, c)
			}
		}
		mu.Lock()
		*dst = res
		mu.Unlock()
	}
	wg.Add(4)
	go stats(&out.TopIPs, join(inFilter(FEvent, append([]string{"auth.failed"}, banTypes...)), "NOT "+challengeFilter), FClientIP)
	go stats(&out.TopAccounts, join(exact(FEvent, "auth.failed"), "NOT "+challengeFilter), "accountName")
	go stats(&out.FailedDomains, inFilter(FEvent, []string{"smtp.dmarc-fail", "smtp.spf-from-fail", "smtp.dkim-fail"}), "domain")
	go func() {
		defer wg.Done()
		rows, err := s.query(ctx, join(tr, inFilter(FEvent, banTypes))+" | sort by (_time) desc", 50)
		if err != nil {
			fail(err)
			return
		}
		mu.Lock()
		out.Bans = rows
		mu.Unlock()
	}()
	wg.Wait()
	if out.TopIPs == nil {
		out.TopIPs = []Count{}
	}
	if out.TopAccounts == nil {
		out.TopAccounts = []Count{}
	}
	if out.FailedDomains == nil {
		out.FailedDomains = []Count{}
	}
	if out.Bans == nil {
		out.Bans = []Event{}
	}
	return out
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	out := in[:0:0]
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// BansSince liefert IP-Sperren nach dem angegebenen Zeitpunkt (älteste zuerst).
func (s *Service) BansSince(ctx context.Context, since time.Time) ([]Event, error) {
	types := []string{"security.authentication-ban", "security.abuse-ban", "security.scan-ban", "security.loiter-ban"}
	q := join(timeRange(since, time.Now().Add(time.Minute)), inFilter(FEvent, types)) + " | sort by (_time) asc"
	return s.query(ctx, q, 200)
}

// CountByEvent zählt Ereignisse je Typ im Zeitraum. Auth-Challenges, die noch
// als auth.failed gespeichert sind, zählen nicht als Fehl-Login.
func (s *Service) CountByEvent(ctx context.Context, start, end time.Time, types []string) (map[string]float64, error) {
	q := join(timeRange(start, end), inFilter(FEvent, types), "NOT "+challengeFilter) + " | stats by (event) count() hits"
	rows, err := s.query(ctx, q, 0)
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, r := range rows {
		n, _ := strconv.ParseFloat(r["hits"], 64)
		out[r[FEvent]] = n
	}
	return out, nil
}
