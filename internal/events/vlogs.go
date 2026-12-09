package events

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// VLogs ist ein minimaler Client für VictoriaLogs.
type VLogs struct {
	base string
	http *http.Client
}

func NewVLogs(base string) *VLogs {
	return &VLogs{base: base, http: &http.Client{Timeout: 20 * time.Second}}
}

// Insert schreibt Events als JSON-Lines.
func (v *VLogs) Insert(ctx context.Context, evs []Event) error {
	if len(evs) == 0 {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, e := range evs {
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	q := url.Values{
		"_time_field":    {FTime},
		"_msg_field":     {FMsg},
		"_stream_fields": {FSource + "," + FGroup},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.base+"/insert/jsonline?"+q.Encode(), &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/stream+json")
	resp, err := v.http.Do(req)
	if err != nil {
		return fmt.Errorf("VictoriaLogs nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("VictoriaLogs HTTP %d: %s", resp.StatusCode, b)
	}
	return nil
}

// Query führt eine LogsQL-Abfrage aus.
func (v *VLogs) Query(ctx context.Context, query string, limit int) ([]Event, error) {
	form := url.Values{"query": {query}}
	if limit > 0 {
		form.Set("limit", strconv.Itoa(limit))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.base+"/select/logsql/query", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := v.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("VictoriaLogs nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("VictoriaLogs HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out []Event
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal(line, &raw); err != nil {
			continue
		}
		ev := Event{}
		for k, val := range raw {
			ev[k] = flattenAny(val)
		}
		out = append(out, ev)
	}
	return out, sc.Err()
}

// Ping prüft die Erreichbarkeit.
func (v *VLogs) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.base+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

// ---------- LogsQL-Bausteine ----------

// lq quotet einen Wert für LogsQL.
func lq(s string) string { return strconv.Quote(s) }

func timeRange(start, end time.Time) string {
	return fmt.Sprintf("_time:[%s, %s)", start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339))
}

func inFilter(field string, vals []string) string {
	q := make([]string, 0, len(vals))
	for _, v := range vals {
		q = append(q, lq(v))
	}
	return fmt.Sprintf("%s:in(%s)", field, strings.Join(q, ", "))
}

func exact(field, val string) string { return fmt.Sprintf("%s:=%s", field, lq(val)) }

// textFilter sucht case-insensitiv in der Volltextzeile.
func textFilter(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return fmt.Sprintf("_msg:~%s", lq("(?i)"+regexp.QuoteMeta(s)))
}

func join(parts ...string) string {
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}
