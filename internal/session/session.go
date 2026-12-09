// Package session verwaltet Anmeldungen im Speicher.
//
// Das Dashboard speichert keine Passwörter auf der Platte. Nach dem Login wird
// der Authorization-Header für Stalwart nur im RAM gehalten und läuft nach
// SessionTTL ab. Ein Neustart des Containers meldet alle ab.
package session

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

type Session struct {
	Token     string
	User      string
	Auth      string // Authorization-Header-Wert für Stalwart ("Basic …" oder "Bearer API_…")
	Edition   string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Store struct {
	mu       sync.RWMutex
	ttl      time.Duration
	sessions map[string]*Session
}

func NewStore(ttl time.Duration) *Store {
	s := &Store{ttl: ttl, sessions: map[string]*Session{}}
	go s.cleanup()
	return s
}

func (s *Store) Create(user, auth, edition string) (*Session, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	now := time.Now()
	sess := &Session{
		Token:     base64.RawURLEncoding.EncodeToString(buf),
		User:      user,
		Auth:      auth,
		Edition:   edition,
		CreatedAt: now,
		ExpiresAt: now.Add(s.ttl),
	}
	s.mu.Lock()
	s.sessions[sess.Token] = sess
	s.mu.Unlock()
	return sess, nil
}

func (s *Store) Get(token string) *Session {
	if token == "" {
		return nil
	}
	s.mu.RLock()
	sess := s.sessions[token]
	s.mu.RUnlock()
	if sess == nil || time.Now().After(sess.ExpiresAt) {
		return nil
	}
	return sess
}

func (s *Store) Delete(token string) {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

func (s *Store) cleanup() {
	t := time.NewTicker(5 * time.Minute)
	for range t.C {
		now := time.Now()
		s.mu.Lock()
		for k, v := range s.sessions {
			if now.After(v.ExpiresAt) {
				delete(s.sessions, k)
			}
		}
		s.mu.Unlock()
	}
}
