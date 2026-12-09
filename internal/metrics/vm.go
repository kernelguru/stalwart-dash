// Package metrics fragt VictoriaMetrics (Prometheus-kompatible API) ab.
package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type VM struct {
	base string
	http *http.Client
}

func NewVM(base string) *VM {
	return &VM{base: base, http: &http.Client{Timeout: 15 * time.Second}}
}

type Point struct {
	T int64   `json:"t"` // Unix-Sekunden
	V float64 `json:"v"`
}

type promResp struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
			Values [][]any           `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func (v *VM) get(ctx context.Context, path string, q url.Values) (*promResp, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("VictoriaMetrics nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	var out promResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("VictoriaMetrics-Antwort nicht lesbar (HTTP %d): %w", resp.StatusCode, err)
	}
	if out.Status != "success" {
		return nil, fmt.Errorf("VictoriaMetrics: %s", out.Error)
	}
	return &out, nil
}

// Scalar führt eine Instant-Query aus und liefert den ersten Wert (0, wenn leer).
func (v *VM) Scalar(ctx context.Context, query string) (float64, bool, error) {
	out, err := v.get(ctx, "/api/v1/query", url.Values{"query": {query}})
	if err != nil {
		return 0, false, err
	}
	// Alle Abfragen liefern Vektoren (Scalar-Queries werden nicht verwendet).
	if len(out.Data.Result) == 0 {
		return 0, false, nil
	}
	return parseSample(out.Data.Result[0].Value), true, nil
}

// Range führt eine Range-Query aus und liefert die erste Serie.
func (v *VM) Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]Point, error) {
	out, err := v.get(ctx, "/api/v1/query_range", url.Values{
		"query": {query},
		"start": {strconv.FormatInt(start.Unix(), 10)},
		"end":   {strconv.FormatInt(end.Unix(), 10)},
		"step":  {strconv.FormatInt(int64(step.Seconds()), 10) + "s"},
	})
	if err != nil {
		return nil, err
	}
	pts := []Point{}
	if len(out.Data.Result) == 0 {
		return pts, nil
	}
	for _, s := range out.Data.Result[0].Values {
		if len(s) != 2 {
			continue
		}
		pts = append(pts, Point{T: int64(toFloat(s[0])), V: parseSample(s)})
	}
	return pts, nil
}

func parseSample(s []any) float64 {
	if len(s) != 2 {
		return 0
	}
	str, ok := s[1].(string)
	if !ok {
		return 0
	}
	f, err := strconv.ParseFloat(str, 64)
	if err != nil {
		return 0
	}
	return f
}

func toFloat(x any) float64 {
	switch t := x.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	}
	return 0
}
