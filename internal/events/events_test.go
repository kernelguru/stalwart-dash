package events

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const sample = `{"events":[{"id":"e1","createdAt":"2026-12-09T14:00:00Z","type":"queue.message-queued",
 "data":{"spanId":12,"queueId":"q42","from":"a@example.org","to":["marc@klemenz.me","b@klemenz.me"],"size":2048,"remoteIp":"203.0.113.9"}}]}`

func TestParsePayload(t *testing.T) {
	evs, err := parsePayload([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	e := evs[0]
	checks := map[string]string{
		FEvent: "queue.message-queued", FGroup: "queue", "queueId": "q42", "spanId": "12",
		"to": "marc@klemenz.me, b@klemenz.me", "size": "2048", FClientIP: "203.0.113.9", FEventID: "e1",
	}
	for k, want := range checks {
		if e[k] != want {
			t.Errorf("%s = %q, want %q", k, e[k], want)
		}
	}
	if !strings.HasPrefix(e[FMsg], "queue.message-queued ") || !strings.Contains(e[FMsg], "from=a@example.org") {
		t.Errorf("_msg = %q", e[FMsg])
	}
	if !e.Time().Equal(time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)) {
		t.Errorf("time = %v", e.Time())
	}
}

func TestSignature(t *testing.T) {
	s := NewService("http://127.0.0.1:1", "geheim", nil)
	mac := hmac.New(sha256.New, []byte("geheim"))
	mac.Write([]byte(sample))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if !s.validSignature([]byte(sample), sig) {
		t.Fatal("gültige Signatur abgelehnt")
	}
	if s.validSignature([]byte(sample+" "), sig) {
		t.Fatal("veränderter Body akzeptiert")
	}
	// Ohne Signatur: 401, bevor überhaupt gespeichert wird.
	rec := httptest.NewRecorder()
	s.WebhookHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook/stalwart", strings.NewReader(sample)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d", rec.Code)
	}
}

func TestLogsQL(t *testing.T) {
	got := join(inFilter(FEvent, []string{"a.b", "c-d"}), exact("queueId", `x"y`), textFilter("a.b+"))
	want := `event:in("a.b", "c-d") queueId:="x\"y" _msg:~"(?i)a\\.b\\+"`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

func TestRing(t *testing.T) {
	r := NewRing(3)
	r.Add([]Event{{"n": "1"}, {"n": "2"}, {"n": "3"}, {"n": "4"}})
	evs, seq := r.Since(0, 0)
	if seq != 4 || len(evs) != 3 || evs[0]["n"] != "2" || evs[2]["n"] != "4" {
		t.Fatalf("seq=%d evs=%v", seq, evs)
	}
	evs, _ = r.Since(3, 0)
	if len(evs) != 1 || evs[0]["n"] != "4" {
		t.Fatalf("since 3: %v", evs)
	}
}

func TestClassifier(t *testing.T) {
	c := NewClassifier([]string{"172.30.0.4"}, "Caddy")

	ch := Event{FEvent: "auth.failed", "details": "Missing Authorization header.", FClientIP: "172.30.0.4"}
	c.Apply(ch)
	if ch[FEvent] != EvAuthChallenge || ch[FOrigEvent] != "auth.failed" || ch[FViaProxy] != "Caddy" {
		t.Fatalf("challenge: %v", ch)
	}
	c.Apply(ch) // idempotent
	if ch[FEvent] != EvAuthChallenge || ch[FOrigEvent] != "auth.failed" {
		t.Fatalf("zweites Apply: %v", ch)
	}

	real := Event{FEvent: "auth.failed", "reason": "Authentication failed", FClientIP: "109.91.183.113"}
	c.Apply(real)
	if real[FEvent] != "auth.failed" || real[FViaProxy] != "" {
		t.Fatalf("echter Fehl-Login verändert: %v", real)
	}
}

func TestChallengeFilter(t *testing.T) {
	want := `NOT event:="auth.challenge" NOT (event:="auth.failed" details:"Missing Authorization header")`
	if notChallenge != want {
		t.Fatalf("\n got %s\nwant %s", notChallenge, want)
	}
}
