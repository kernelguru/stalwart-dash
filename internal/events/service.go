package events

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Service bündelt Annahme, Speicherung und Abfrage der Events.
type Service struct {
	VL     *VLogs
	Ring   *Ring
	Class  *Classifier
	secret []byte

	received atomic.Int64
	lastMu   sync.RWMutex
	lastAt   time.Time
	lastErr  string
}

func NewService(vlURL, secret string, cls *Classifier) *Service {
	if cls == nil {
		cls = NewClassifier(nil, "")
	}
	return &Service{VL: NewVLogs(vlURL), Ring: NewRing(3000), Class: cls, secret: []byte(secret)}
}

// classify ordnet Ereignisse ein und erneuert die Volltextzeile.
func (s *Service) classify(evs []Event) {
	for _, e := range evs {
		s.Class.Apply(e)
		if e[FEvent] == EvAuthChallenge || e[FViaProxy] != "" {
			e[FMsg] = summary(e)
		}
	}
}

// query fragt VictoriaLogs ab und ordnet auch ältere Einträge neu ein.
func (s *Service) query(ctx context.Context, q string, limit int) ([]Event, error) {
	evs, err := s.VL.Query(ctx, q, limit)
	if err == nil {
		for _, e := range evs {
			if e[FEvent] != "" {
				s.Class.Apply(e)
			}
		}
	}
	return evs, err
}

func (s *Service) HasSecret() bool { return len(s.secret) > 0 }

// Stats für die Statusanzeige.
type Stats struct {
	Received  int64     `json:"received"`
	LastAt    time.Time `json:"lastAt,omitempty"`
	LastError string    `json:"lastError,omitempty"`
	Secret    bool      `json:"secretConfigured"`
}

func (s *Service) Stats() Stats {
	s.lastMu.RLock()
	defer s.lastMu.RUnlock()
	return Stats{Received: s.received.Load(), LastAt: s.lastAt, LastError: s.lastErr, Secret: s.HasSecret()}
}

// WebhookHandler nimmt POSTs von Stalwart an (X-Signature = base64(HMAC-SHA256(body))).
func (s *Service) WebhookHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.HasSecret() {
			http.Error(w, "WEBHOOK_SECRET nicht gesetzt", http.StatusServiceUnavailable)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
		if err != nil {
			http.Error(w, "body zu groß", http.StatusRequestEntityTooLarge)
			return
		}
		if !s.validSignature(body, r.Header.Get("X-Signature")) {
			slog.Warn("webhook: ungültige Signatur", "remote", r.RemoteAddr)
			http.Error(w, "ungültige Signatur", http.StatusUnauthorized)
			return
		}
		evs, err := parsePayload(body)
		if err != nil {
			http.Error(w, "ungültiges JSON", http.StatusBadRequest)
			return
		}
		s.classify(evs)
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if err := s.VL.Insert(ctx, evs); err != nil {
			// 503: Stalwart versucht es später erneut.
			s.setLast(err.Error())
			slog.Error("webhook: speichern fehlgeschlagen", "err", err)
			http.Error(w, "speichern fehlgeschlagen", http.StatusServiceUnavailable)
			return
		}
		s.Ring.Add(evs)
		s.received.Add(int64(len(evs)))
		s.setLast("")
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Service) setLast(errMsg string) {
	s.lastMu.Lock()
	if errMsg == "" {
		s.lastAt = time.Now().UTC()
	}
	s.lastErr = errMsg
	s.lastMu.Unlock()
}

func (s *Service) validSignature(body []byte, sig string) bool {
	if sig == "" {
		return false
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write(body)
	want := mac.Sum(nil)
	got, err := base64.StdEncoding.DecodeString(sig)
	if err != nil {
		got, err = base64.RawStdEncoding.DecodeString(sig)
		if err != nil {
			return false
		}
	}
	return hmac.Equal(want, got)
}

// WebhookEvents sind die Ereignisse, die die Einrichtung in Stalwart abonniert.
// Namen laut https://stalw.art/docs/ref/events (Stalwart 1.2).
var WebhookEvents = []string{
	// SMTP-Annahme
	"smtp.connection-start", "smtp.connection-end", "smtp.ehlo", "smtp.mail-from", "smtp.rcpt-to",
	"smtp.mailbox-does-not-exist", "smtp.relay-not-allowed", "smtp.rcpt-to-greylisted",
	"smtp.too-many-recipients", "smtp.too-many-invalid-rcpt", "smtp.message-too-large",
	"smtp.message-parse-failed", "smtp.loop-detected", "smtp.mail-from-unauthenticated",
	"smtp.mail-from-unauthorized", "smtp.mail-from-not-allowed", "smtp.rate-limit-exceeded",
	"smtp.concurrency-limit-exceeded", "smtp.spf-from-pass", "smtp.spf-from-fail",
	"smtp.dkim-pass", "smtp.dkim-fail", "smtp.dmarc-pass", "smtp.dmarc-fail",
	"smtp.iprev-pass", "smtp.iprev-fail", "smtp.arc-pass", "smtp.arc-fail",
	// Queue
	"queue.message-queued", "queue.authenticated-message-queued", "queue.dsn-queued",
	"queue.report-queued", "queue.rescheduled", "queue.quota-exceeded",
	"queue.rate-limit-exceeded", "queue.back-pressure",
	// Zustellung
	"delivery.attempt-start", "delivery.delivered", "delivery.failed", "delivery.completed",
	"delivery.rcpt-to-rejected", "delivery.message-rejected", "delivery.mail-from-rejected",
	"delivery.connect-error", "delivery.mx-lookup-failed", "delivery.null-mx",
	"delivery.start-tls-error", "delivery.dsn-perm-fail", "delivery.dsn-temp-fail",
	"delivery.double-bounce",
	// Einlieferung ins Postfach
	"message-ingest.ham", "message-ingest.spam", "message-ingest.duplicate",
	"message-ingest.error", "message-ingest.imap-append", "message-ingest.jmap-append",
	"spam.classify",
	// Anmeldung und Sicherheit
	"auth.success", "auth.failed", "auth.too-many-attempts", "auth.error",
	"security.authentication-ban", "security.abuse-ban", "security.scan-ban",
	"security.loiter-ban", "security.ip-blocked", "security.ip-unauthorized", "security.unauthorized",
}
