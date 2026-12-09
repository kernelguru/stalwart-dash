package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/kernelguru/stalwart-dash/internal/session"
	"github.com/kernelguru/stalwart-dash/internal/stalwart"
)

// handleJMAP reicht Verwaltungsaufrufe (nur Methoden mit "x:"-Präfix) mit den
// Rechten des angemeldeten Admins an Stalwart weiter. Stalwart prüft die
// Berechtigungen selbst, das Dashboard erweitert sie nicht.
func (s *Server) handleJMAP(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type application/json erwartet")
		return
	}
	var req struct {
		MethodCalls []json.RawMessage `json:"methodCalls"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil || len(req.MethodCalls) == 0 {
		writeError(w, http.StatusBadRequest, "methodCalls fehlt oder ist ungültig")
		return
	}
	if len(req.MethodCalls) > 32 {
		writeError(w, http.StatusBadRequest, "Zu viele Aufrufe in einer Anfrage")
		return
	}
	var writes []string
	for _, c := range req.MethodCalls {
		var call []json.RawMessage
		var name string
		if json.Unmarshal(c, &call) != nil || len(call) != 3 || json.Unmarshal(call[0], &name) != nil {
			writeError(w, http.StatusBadRequest, "Ungültiger Methodenaufruf")
			return
		}
		if !strings.HasPrefix(name, "x:") {
			writeError(w, http.StatusForbidden, "Nur Verwaltungsmethoden (x:…) sind erlaubt: "+name)
			return
		}
		if strings.HasSuffix(name, "/set") {
			writes = append(writes, name)
		}
	}
	calls, _ := json.Marshal(req.MethodCalls)

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	res, err := s.stalwart.JMAPRaw(ctx, sess.Auth, calls)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, stalwart.ErrUnauthorized) {
			// Passwort in Stalwart geändert oder Konto gesperrt: Sitzung beenden.
			s.sessions.Delete(sess.Token)
			status = http.StatusUnauthorized
		} else if errors.Is(err, stalwart.ErrForbidden) {
			status = http.StatusForbidden
		}
		writeError(w, status, err.Error())
		return
	}
	if len(writes) > 0 {
		slog.Info("verwaltung", "user", sess.User, "methods", strings.Join(writes, ","))
	}
	writeJSON(w, http.StatusOK, map[string]json.RawMessage{"methodResponses": res})
}
