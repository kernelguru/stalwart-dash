// Package api stellt die HTTP-API für Web-GUI und iOS-App bereit.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kernelguru/stalwart-dash/internal/alerts"
	"github.com/kernelguru/stalwart-dash/internal/config"
	"github.com/kernelguru/stalwart-dash/internal/events"
	"github.com/kernelguru/stalwart-dash/internal/metrics"
	"github.com/kernelguru/stalwart-dash/internal/session"
	"github.com/kernelguru/stalwart-dash/internal/stalwart"
)

const cookieName = "sd_session"

type Server struct {
	cfg      *config.Config
	sessions *session.Store
	stalwart *stalwart.Client
	vm       *metrics.VM
	dash     *metrics.Dashboard
	events   *events.Service
	alerts   *alerts.Watcher
	static   fs.FS
	limiter  *loginLimiter
	version  string
}

func New(cfg *config.Config, static fs.FS, version string) *Server {
	vm := metrics.NewVM(cfg.VMURL)
	st := stalwart.New(cfg.StalwartURL, cfg.StalwartInsecure)
	ev := events.NewService(cfg.VLURL, cfg.WebhookSecret, events.NewClassifier(cfg.ProxyIPs, cfg.ProxyName))
	return &Server{
		cfg:      cfg,
		sessions: session.NewStore(cfg.SessionTTL),
		stalwart: st,
		vm:       vm,
		dash:     metrics.NewDashboard(vm, cfg.MetricPrefix, cfg.ScrapeJob),
		events:   ev,
		alerts: alerts.New(cfg.DataDir, alerts.Deps{
			Stalwart: st, VM: vm, Events: ev, Prefix: cfg.MetricPrefix,
			ScrapeJob: cfg.ScrapeJob, PublicURL: cfg.PublicURL,
		}, cfg.GotifyURL, cfg.GotifyToken),
		static:  static,
		limiter: newLoginLimiter(5, time.Minute),
		version: version,
	}
}

// StartBackground startet den Alarm-Wächter.
func (s *Server) StartBackground(ctx context.Context) { go s.alerts.Run(ctx) }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.Handle("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
	mux.Handle("GET /api/v1/status", s.requireAuth(s.handleStatus))
	mux.Handle("GET /api/v1/overview", s.requireAuth(s.handleOverview))
	mux.Handle("GET /api/v1/timeseries", s.requireAuth(s.handleTimeseries))
	mux.Handle("GET /api/v1/mails", s.requireAuth(s.handleMails))
	mux.Handle("GET /api/v1/mails/detail", s.requireAuth(s.handleMailDetail))
	mux.Handle("GET /api/v1/events", s.requireAuth(s.handleSearch))
	mux.Handle("GET /api/v1/events/live", s.requireAuth(s.handleLive))
	mux.Handle("GET /api/v1/security", s.requireAuth(s.handleSecurity))
	mux.Handle("GET /api/v1/webhook", s.requireAuth(s.handleWebhookStatus))
	mux.Handle("POST /api/v1/webhook/setup", s.requireAuth(s.handleWebhookSetup))
	mux.Handle("POST /api/v1/jmap", s.requireAuth(s.handleJMAP))
	mux.Handle("GET /api/v1/alerts", s.requireAuth(s.handleAlerts))
	mux.Handle("PUT /api/v1/alerts", s.requireAuth(s.handleAlertsUpdate))
	mux.Handle("POST /api/v1/alerts/test", s.requireAuth(s.handleAlertsTest))

	// Empfang der Stalwart-Telemetrie (per HMAC-Signatur geschützt, kein Login).
	mux.Handle("POST /webhook/stalwart", s.events.WebhookHandler())
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "Unbekannter API-Pfad")
	})

	mux.Handle("/", s.spa())
	return securityHeaders(logRequests(mux))
}

// ---------- Auth ----------

type ctxKey struct{}

func (s *Server) token(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) requireAuth(next func(http.ResponseWriter, *http.Request, *session.Session)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess := s.sessions.Get(s.token(r))
		if sess == nil {
			writeError(w, http.StatusUnauthorized, "Nicht angemeldet")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)), sess)
	})
}

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
	APIKey   string `json:"apiKey"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.limiter.allow(ip) {
		writeError(w, http.StatusTooManyRequests, "Zu viele Anmeldeversuche, bitte eine Minute warten")
		return
	}
	var req loginReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	var auth, user string
	switch {
	case req.APIKey != "":
		auth, user = "Bearer "+strings.TrimSpace(req.APIKey), "API-Schlüssel"
	case req.Username != "" && req.Password != "":
		auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(req.Username+":"+req.Password))
		user = req.Username
	default:
		writeError(w, http.StatusBadRequest, "Benutzername und Passwort oder API-Schlüssel angeben")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.stalwart.VerifyAdmin(ctx, auth); err != nil {
		switch {
		case errors.Is(err, stalwart.ErrUnauthorized):
			slog.Warn("login fehlgeschlagen", "ip", ip, "user", user)
			writeError(w, http.StatusUnauthorized, "Benutzername oder Passwort falsch")
		case errors.Is(err, stalwart.ErrForbidden):
			writeError(w, http.StatusForbidden, "Dieses Konto hat keine Administratorrechte in Stalwart")
		default:
			slog.Error("login: stalwart-fehler", "err", err)
			writeError(w, http.StatusBadGateway, err.Error())
		}
		return
	}
	edition := ""
	if info, err := s.stalwart.AccountInfo(ctx, auth); err == nil {
		if e, ok := info["edition"].(string); ok {
			edition = e
		}
	}
	sess, err := s.sessions.Create(user, auth, edition)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Sitzung konnte nicht erstellt werden")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    sess.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		Expires:  sess.ExpiresAt,
	})
	slog.Info("login", "ip", ip, "user", user)
	// Das Token geht auch in den Body, damit die iOS-App es als Bearer nutzen kann.
	writeJSON(w, http.StatusOK, map[string]any{
		"token":     sess.Token,
		"user":      sess.User,
		"edition":   sess.Edition,
		"expiresAt": sess.ExpiresAt,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.sessions.Delete(s.token(r))
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, _ *http.Request, sess *session.Session) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user":        sess.User,
		"edition":     sess.Edition,
		"expiresAt":   sess.ExpiresAt,
		"stalwartUrl": s.cfg.StalwartURL,
		"version":     s.version,
	})
}

// ---------- Daten ----------

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	type comp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}
	var st, vm, vl comp
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		if err := s.events.VL.Ping(ctx); err != nil {
			vl.Error = err.Error()
		} else {
			vl.OK = true
		}
	}()
	go func() {
		defer wg.Done()
		if err := s.stalwart.Ready(ctx); err != nil {
			st.Error = err.Error()
		} else {
			st.OK = true
		}
	}()
	go func() {
		defer wg.Done()
		if _, _, err := s.vm.Scalar(ctx, "vector(1)"); err != nil {
			vm.Error = err.Error()
		} else {
			vm.OK = true
		}
	}()
	wg.Wait()
	writeJSON(w, http.StatusOK, map[string]any{
		"stalwart": st, "victoriametrics": vm, "victorialogs": vl,
		"webhook": s.events.Stats(), "version": s.version,
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	o := s.dash.Overview(ctx)
	s.mergeEventCounts(ctx, o)
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) handleTimeseries(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	rng := r.URL.Query().Get("range")
	if rng == "" {
		rng = "24h"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	ts, err := s.dash.Timeseries(ctx, rng)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

// ---------- Web-GUI ----------

func (s *Server) spa() http.Handler {
	files := http.FileServer(http.FS(s.static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if f, err := s.static.Open(p); err == nil {
				f.Close()
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		// Client-Routing: alles Unbekannte bekommt index.html.
		w.Header().Set("Cache-Control", "no-cache")
		data, err := fs.ReadFile(s.static, "index.html")
		if err != nil {
			http.Error(w, "Web-GUI nicht gebaut", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})
}

// ---------- Helfer ----------

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(c int) { s.status = c; s.ResponseWriter.WriteHeader(c) }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		slog.Debug("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

// loginLimiter begrenzt Anmeldeversuche pro IP (einfaches Fenster).
type loginLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newLoginLimiter(max int, window time.Duration) *loginLimiter {
	return &loginLimiter{max: max, window: window, hits: map[string][]time.Time{}}
}

func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[ip] = kept
		return false
	}
	l.hits[ip] = append(kept, now)
	if len(l.hits) > 10000 { // Speicher begrenzen
		l.hits = map[string][]time.Time{}
	}
	return true
}
