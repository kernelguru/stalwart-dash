package alerts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/kernelguru/stalwart-dash/internal/events"
	"github.com/kernelguru/stalwart-dash/internal/metrics"
	"github.com/kernelguru/stalwart-dash/internal/stalwart"
)

func TestWatcherFiresAndResolves(t *testing.T) {
	var mu sync.Mutex
	queue := "40"
	ready := http.StatusServiceUnavailable
	var sent []map[string]any

	vm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		v := "0"
		mu.Lock()
		switch {
		case strings.HasPrefix(q, "max(up"):
			v = "1"
		case strings.Contains(q, "queue_messages"):
			v = queue
		}
		mu.Unlock()
		w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[0,"` + v + `"]}]}}`))
	}))
	defer vm.Close()
	st := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.WriteHeader(ready)
	}))
	defer st.Close()
	gotify := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Gotify-Key") != "tok" {
			w.WriteHeader(401)
			return
		}
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		sent = append(sent, m)
		mu.Unlock()
	}))
	defer gotify.Close()

	w := New(t.TempDir(), Deps{
		Stalwart: stalwart.New(st.URL, false), VM: metrics.NewVM(vm.URL),
		Events: events.NewService("http://127.0.0.1:1", "", nil), Prefix: "stalwart_", ScrapeJob: "stalwart",
	}, gotify.URL, "tok")

	w.check(context.Background())
	titles := func() []string {
		mu.Lock()
		defer mu.Unlock()
		var out []string
		for _, m := range sent {
			out = append(out, m["title"].(string))
		}
		return out
	}
	got := titles()
	if len(got) != 2 || !strings.Contains(strings.Join(got, "|"), "Stalwart nicht erreichbar") || !strings.Contains(strings.Join(got, "|"), "Queue zu lang") {
		t.Fatalf("erste Runde: %v", got)
	}
	// Zweite Runde ohne Änderung: keine neue Nachricht.
	w.check(context.Background())
	if n := len(titles()); n != 2 {
		t.Fatalf("doppelte Meldung: %d", n)
	}
	// Problem behoben: Entwarnungen.
	mu.Lock()
	queue, ready = "1", http.StatusOK
	mu.Unlock()
	w.check(context.Background())
	got = titles()
	if len(got) != 4 || !strings.HasPrefix(got[2], "✅") {
		t.Fatalf("Entwarnung fehlt: %v", got)
	}
	if v := w.View(); v.TokenSet != true || v.Config.GotifyToken != "" || len(v.History) != 4 {
		t.Fatalf("View: tokenSet=%v token=%q history=%d", v.TokenSet, v.Config.GotifyToken, len(v.History))
	}
}
