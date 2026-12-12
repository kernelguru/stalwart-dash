package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kernelguru/stalwart-dash/internal/events"
	"github.com/kernelguru/stalwart-dash/internal/session"
	"github.com/kernelguru/stalwart-dash/internal/stalwart"
)

var rangeDurations = map[string]time.Duration{
	"1h":  time.Hour,
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
	"90d": 90 * 24 * time.Hour,
}

func parseRange(r *http.Request, def string) time.Duration {
	if d, ok := rangeDurations[r.URL.Query().Get("range")]; ok {
		return d
	}
	return rangeDurations[def]
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

// ---------- Mail-Verlauf ----------

func (s *Server) handleMails(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	page, err := s.events.Mails(ctx, events.MailFilter{
		Range:     parseRange(r, "24h"),
		Before:    parseTime(q.Get("before")),
		Text:      q.Get("q"),
		Direction: q.Get("direction"),
		Status:    q.Get("status"),
		Limit:     limit,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleMailDetail(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	q := r.URL.Query()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	evs, err := s.events.MailDetail(ctx, q.Get("queueId"), q.Get("spanId"), parseTime(q.Get("t")))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if evs == nil {
		evs = []events.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": evs})
}

// ---------- Logs ----------

func (s *Server) handleLive(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	since, _ := strconv.ParseUint(r.URL.Query().Get("since"), 10, 64)
	hide := !showChallenges(r)
	evs, seq := s.events.Ring.Since(since, 500)
	// Nach einem Neustart ist der Ringpuffer leer: die letzte Stunde aus VictoriaLogs holen.
	if since == 0 && len(evs) == 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if hist, err := s.events.Search(ctx, events.LogFilter{Range: time.Hour, Limit: 200, HideChallenges: hide}); err == nil {
			slices.Reverse(hist)
			evs = hist
		}
	}
	if hide {
		evs = slices.DeleteFunc(slices.Clone(evs), func(e events.Event) bool { return e[events.FEvent] == events.EvAuthChallenge })
	}
	if evs == nil {
		evs = []events.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"seq": seq, "events": evs})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	q := r.URL.Query()
	var groups []string
	if g := q.Get("groups"); g != "" {
		groups = strings.Split(g, ",")
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	evs, err := s.events.Search(ctx, events.LogFilter{
		Range:  parseRange(r, "24h"),
		Before: parseTime(q.Get("before")),
		Text:   q.Get("q"),
		Groups: groups,
		Limit:  limit,
		// Standard: ausblenden; mit ?challenges=1 anzeigen.
		HideChallenges: !showChallenges(r),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if evs == nil {
		evs = []events.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": evs})
}

// showChallenges: Auth-Challenges (401 vor dem Login) sind standardmäßig ausgeblendet.
func showChallenges(r *http.Request) bool {
	v := r.URL.Query().Get("challenges")
	return v == "1" || v == "true"
}

// ---------- Sicherheit ----------

func (s *Server) handleSecurity(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.events.Security(ctx, parseRange(r, "24h")))
}

// ---------- Webhook-Einrichtung ----------

type stalwartHook struct {
	ID           string `json:"id"`
	URL          string `json:"url"`
	Enable       *bool  `json:"enable"`
	Level        string `json:"level"`
	EventsPolicy string `json:"eventsPolicy"`
}

func (s *Server) listHooks(ctx context.Context, auth string) ([]stalwartHook, error) {
	res, err := s.stalwart.JMAP(ctx, auth,
		stalwart.Call{Name: "x:WebHook/query", Args: map[string]any{}, ID: "q"},
		stalwart.Call{Name: "x:WebHook/get", Args: map[string]any{
			"#ids": map[string]any{"resultOf": "q", "name": "x:WebHook/query", "path": "/ids"},
		}, ID: "g"},
	)
	if err != nil {
		return nil, err
	}
	for _, r := range res {
		if typ, isErr := r.MethodError(); isErr {
			return nil, fmt.Errorf("stalwart: %s", typ)
		}
		if r.Name == "x:WebHook/get" {
			var out struct {
				List []stalwartHook `json:"list"`
			}
			if err := json.Unmarshal(r.Args, &out); err != nil {
				return nil, err
			}
			return out.List, nil
		}
	}
	return []stalwartHook{}, nil
}

func (s *Server) handleWebhookStatus(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	resp := map[string]any{"stats": s.events.Stats(), "events": events.WebhookEvents}
	hooks, err := s.listHooks(ctx, sess.Auth)
	if err != nil {
		resp["stalwartError"] = err.Error()
	} else {
		resp["hooks"] = hooks
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleWebhookSetup(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.events.HasSecret() {
		writeError(w, http.StatusPreconditionFailed, "WEBHOOK_SECRET ist in der .env nicht gesetzt")
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil || !strings.HasPrefix(req.URL, "http") {
		writeError(w, http.StatusBadRequest, "Gültige Webhook-URL angeben")
		return
	}
	evSet := map[string]bool{}
	for _, e := range events.WebhookEvents {
		evSet[e] = true
	}
	hook := map[string]any{
		"url":          req.URL,
		"enable":       true,
		"level":        "debug",
		"eventsPolicy": "include",
		"events":       evSet,
		"lossy":        false,
		"httpAuth":     map[string]any{"@type": "Unauthenticated"},
		"httpHeaders":  map[string]any{},
		"signatureKey": map[string]any{"@type": "Value", "secret": s.cfg.WebhookSecret},
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	hooks, err := s.listHooks(ctx, sess.Auth)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	args := map[string]any{}
	existing := ""
	for _, h := range hooks {
		if h.URL == req.URL {
			existing = h.ID
		}
	}
	if existing != "" {
		args["update"] = map[string]any{existing: hook}
	} else {
		args["create"] = map[string]any{"dash": hook}
	}
	res, err := s.stalwart.JMAP(ctx, sess.Auth, stalwart.Call{Name: "x:WebHook/set", Args: args, ID: "s"})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if len(res) == 0 {
		writeError(w, http.StatusBadGateway, "leere Antwort von Stalwart")
		return
	}
	if typ, isErr := res[0].MethodError(); isErr {
		writeError(w, http.StatusBadGateway, "Stalwart: "+typ)
		return
	}
	var set struct {
		NotCreated map[string]struct {
			Type        string `json:"type"`
			Description string `json:"description"`
		} `json:"notCreated"`
		NotUpdated map[string]struct {
			Type        string `json:"type"`
			Description string `json:"description"`
		} `json:"notUpdated"`
	}
	_ = json.Unmarshal(res[0].Args, &set)
	for _, e := range set.NotCreated {
		writeError(w, http.StatusBadGateway, "Stalwart hat den Webhook abgelehnt: "+strings.TrimSpace(e.Type+" "+e.Description))
		return
	}
	for _, e := range set.NotUpdated {
		writeError(w, http.StatusBadGateway, "Stalwart hat die Änderung abgelehnt: "+strings.TrimSpace(e.Type+" "+e.Description))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": existing != ""})
}
