package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/kernelguru/stalwart-dash/internal/alerts"
	"github.com/kernelguru/stalwart-dash/internal/session"
)

func (s *Server) handleAlerts(w http.ResponseWriter, _ *http.Request, _ *session.Session) {
	writeJSON(w, http.StatusOK, s.alerts.View())
}

func (s *Server) handleAlertsUpdate(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	var c alerts.Config
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "Ungültige Einstellungen")
		return
	}
	if err := s.alerts.Update(c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.alerts.View())
}

func (s *Server) handleAlertsTest(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.alerts.Test(ctx); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
