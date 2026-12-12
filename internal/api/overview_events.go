package api

import (
	"context"
	"time"

	"github.com/kernelguru/stalwart-dash/internal/metrics"
)

// Kacheln, die sich auch aus den Webhook-Ereignissen zählen lassen.
var eventCards = map[string][]string{
	"dmarcPass":    {"smtp.dmarc-pass"},
	"dmarcFail":    {"smtp.dmarc-fail"},
	"dkimPass":     {"smtp.dkim-pass"},
	"dkimFail":     {"smtp.dkim-fail"},
	"spfPass":      {"smtp.spf-from-pass"},
	"spfFail":      {"smtp.spf-from-fail"},
	"authFailed":   {"auth.failed"},
	"authOk":       {"auth.success"},
	"ipBlocked":    {"security.ip-blocked"},
	"bans":         {"security.authentication-ban", "security.abuse-ban", "security.scan-ban", "security.loiter-ban"},
	"unauthorized": {"security.unauthorized", "security.ip-unauthorized"},
	"rateLimit":    {"smtp.rate-limit-exceeded", "smtp.concurrency-limit-exceeded", "queue.rate-limit-exceeded"},
}

// Kacheln, bei denen die Ereignisse maßgeblich sind: Die Stalwart-Metrik
// auth_failed_total zählt auch Auth-Challenges (401 vor dem Login) mit und
// wäre deshalb viel zu hoch.
var eventAuthoritative = map[string]bool{"authFailed": true}

// mergeEventCounts ergänzt die Metrik-Kacheln um gezählte Ereignisse. Es gilt der
// größere Wert: Metriken reichen weiter zurück, Ereignisse sind vollständiger,
// weil Stalwart eine Metrik erst nach dem ersten Vorkommen exportiert.
func (s *Server) mergeEventCounts(ctx context.Context, o *metrics.Overview) {
	if !s.events.HasSecret() {
		return
	}
	var types []string
	for _, t := range eventCards {
		types = append(types, t...)
	}
	now := time.Now()
	cur, err := s.events.CountByEvent(ctx, now.Add(-24*time.Hour), now, types)
	if err != nil {
		return
	}
	prev, _ := s.events.CountByEvent(ctx, now.Add(-48*time.Hour), now.Add(-24*time.Hour), types)
	sum := func(m map[string]float64, ts []string) float64 {
		var v float64
		for _, t := range ts {
			v += m[t]
		}
		return v
	}
	apply := func(cards []metrics.Card) {
		for i := range cards {
			ts, ok := eventCards[cards[i].Key]
			if !ok {
				continue
			}
			own := eventAuthoritative[cards[i].Key]
			if v := sum(cur, ts); own || v > cards[i].Value {
				cards[i].Value = v
			}
			cards[i].Present = true
			if prev != nil {
				pv := sum(prev, ts)
				if own || cards[i].Previous == nil || pv > *cards[i].Previous {
					cards[i].Previous = &pv
				}
			}
		}
	}
	apply(o.Security)
	apply(o.MailAuth)
}
