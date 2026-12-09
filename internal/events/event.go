// Package events nimmt Stalwart-Telemetrie-Webhooks an, speichert sie in
// VictoriaLogs und baut daraus Mail-Verlauf, Live-Logs und Sicherheitsdaten.
package events

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Event ist ein einzelnes, flach gespeichertes Ereignis. Alle Werte sind
// Strings, so wie VictoriaLogs sie auch wieder ausgibt.
type Event map[string]string

// Felder, die das Dashboard selbst setzt.
const (
	FTime     = "_time"
	FMsg      = "_msg"
	FEvent    = "event"     // z. B. "smtp.mail-from"
	FGroup    = "group"     // z. B. "smtp"
	FEventID  = "eventId"   // ID aus dem Webhook
	FClientIP = "client_ip" // remoteIp oder ip, vereinheitlicht
	FSource   = "source"
)

// webhookPayload ist der Body, den Stalwart an den Webhook schickt.
type webhookPayload struct {
	Events []struct {
		ID        any                        `json:"id"`
		CreatedAt string                     `json:"createdAt"`
		Type      string                     `json:"type"`
		Data      map[string]json.RawMessage `json:"data"`
	} `json:"events"`
}

// parsePayload wandelt den Webhook-Body in flache Events um.
func parsePayload(body []byte) ([]Event, error) {
	var p webhookPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(p.Events))
	for _, e := range p.Events {
		ev := Event{}
		for k, raw := range e.Data {
			if v := flatten(raw); v != "" {
				ev[k] = v
			}
		}
		ts := e.CreatedAt
		if _, err := time.Parse(time.RFC3339Nano, ts); err != nil {
			ts = time.Now().UTC().Format(time.RFC3339Nano)
		}
		ev[FTime] = ts
		ev[FEvent] = e.Type
		ev[FGroup], _, _ = strings.Cut(e.Type, ".")
		ev[FEventID] = flattenAny(e.ID)
		ev[FSource] = "stalwart"
		if ip := firstNonEmpty(ev["remoteIp"], ev["ip"]); ip != "" {
			ev[FClientIP] = ip
		}
		ev[FMsg] = summary(ev)
		out = append(out, ev)
	}
	return out, nil
}

// flatten macht aus einem JSON-Wert einen lesbaren String.
func flatten(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return flattenAny(v)
}

func flattenAny(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			if s := flattenAny(x); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

// summary ist die Volltextzeile (_msg) für die Suche.
func summary(ev Event) string {
	keys := make([]string, 0, len(ev))
	for k := range ev {
		if strings.HasPrefix(k, "_") || k == FEvent || k == FGroup || k == FEventID || k == FSource || k == FClientIP {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(ev[FEvent])
	for _, k := range keys {
		b.WriteString(" ")
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(ev[k])
	}
	return b.String()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// Time liefert den Zeitstempel eines Events.
func (e Event) Time() time.Time {
	t, _ := time.Parse(time.RFC3339Nano, e[FTime])
	return t
}
