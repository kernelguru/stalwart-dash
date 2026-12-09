// Package stalwart spricht die Stalwart-1.2-APIs an (JMAP-Management unter
// /jmap/, /api/account, Health-Checks).
package stalwart

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var (
	ErrUnauthorized = errors.New("anmeldung bei Stalwart fehlgeschlagen")
	ErrForbidden    = errors.New("konto hat keine Administratorrechte")
)

type Client struct {
	base string
	http *http.Client
}

func New(base string, insecure bool) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // bewusst per Option
	}
	return &Client{base: base, http: &http.Client{Transport: tr, Timeout: 20 * time.Second}}
}

// Call ist ein JMAP-Methodenaufruf: [name, argumente, callId].
type Call struct {
	Name string
	Args any
	ID   string
}

func (c Call) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{c.Name, c.Args, c.ID})
}

// Response ist eine JMAP-Methodenantwort.
type Response struct {
	Name string
	Args json.RawMessage
	ID   string
}

func (r *Response) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if len(raw) != 3 {
		return fmt.Errorf("unerwartete JMAP-Antwort")
	}
	if err := json.Unmarshal(raw[0], &r.Name); err != nil {
		return err
	}
	r.Args = raw[1]
	return json.Unmarshal(raw[2], &r.ID)
}

// MethodError liefert den JMAP-Fehlertyp, falls die Antwort ein "error" ist.
func (r Response) MethodError() (string, bool) {
	if r.Name != "error" {
		return "", false
	}
	var e struct {
		Type        string `json:"type"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(r.Args, &e)
	if e.Description != "" {
		return e.Type + ": " + e.Description, true
	}
	return e.Type, true
}

// JMAP schickt Methodenaufrufe an /jmap/ mit den Rechten aus auth.
func (c *Client) JMAP(ctx context.Context, auth string, calls ...Call) ([]Response, error) {
	body, err := json.Marshal(map[string]any{
		"using":       []string{"urn:ietf:params:jmap:core", "urn:stalwart:jmap"},
		"methodCalls": calls,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/jmap/", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("stalwart nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusForbidden:
		return nil, ErrForbidden
	default:
		return nil, fmt.Errorf("stalwart antwortet mit HTTP %d: %s", resp.StatusCode, truncate(data))
	}
	var out struct {
		MethodResponses []Response `json:"methodResponses"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("JMAP-Antwort nicht lesbar: %w", err)
	}
	return out.MethodResponses, nil
}

// JMAPRaw reicht bereits geprüfte Methodenaufrufe unverändert an Stalwart
// weiter und liefert die rohen methodResponses zurück.
func (c *Client) JMAPRaw(ctx context.Context, auth string, calls json.RawMessage) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{
		"using":       []string{"urn:ietf:params:jmap:core", "urn:stalwart:jmap"},
		"methodCalls": calls,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/jmap/", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("stalwart nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusForbidden:
		return nil, ErrForbidden
	default:
		return nil, fmt.Errorf("stalwart antwortet mit HTTP %d: %s", resp.StatusCode, truncate(data))
	}
	var out struct {
		MethodResponses json.RawMessage `json:"methodResponses"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("JMAP-Antwort nicht lesbar: %w", err)
	}
	return out.MethodResponses, nil
}

// VerifyAdmin prüft, ob die Zugangsdaten gültig sind und Konten verwalten dürfen.
func (c *Client) VerifyAdmin(ctx context.Context, auth string) error {
	res, err := c.JMAP(ctx, auth, Call{Name: "x:Account/query", Args: map[string]any{"limit": 1}, ID: "c1"})
	if err != nil {
		return err
	}
	if len(res) == 0 {
		return fmt.Errorf("leere JMAP-Antwort")
	}
	if typ, isErr := res[0].MethodError(); isErr {
		if typ == "forbidden" || bytes.Contains([]byte(typ), []byte("forbidden")) {
			return ErrForbidden
		}
		return fmt.Errorf("stalwart meldet: %s", typ)
	}
	return nil
}

// AccountInfo liest /api/account (Rechte, Edition, Sprache). Best effort.
func (c *Client) AccountInfo(ctx context.Context, auth string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/account", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// Ready fragt /healthz/ready ab.
func (c *Client) Ready(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/healthz/ready", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func truncate(b []byte) string {
	if len(b) > 300 {
		return string(b[:300]) + "…"
	}
	return string(b)
}
