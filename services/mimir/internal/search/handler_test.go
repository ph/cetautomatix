package search

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/guard"
	"github.com/ph/cetautomatix/services/mimir/internal/lookup"
)

func logLines(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(logs.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestHandler(t *testing.T) {
	s, _ := openStore(t)
	fill(t, s, fixture)
	tests := []struct {
		name      string
		c         Catalog
		target    string
		status    int
		body      string // a part of the body
		mode      string
		outcome   string
		matches   float64
		hasDetail bool
	}{
		{name: "empty", c: s, target: "/search", status: 200, body: `{"catalog_size":11,"matches":0,"books":[]}`,
			mode: ModeEmpty, outcome: "ok"},
		{name: "text", c: s, target: "/search?q=gosc", status: 200, body: `"matches":2`, mode: ModeText, outcome: "ok", matches: 2},
		{name: "isbn", c: s, target: "/search?q=978-2-01-400200-3", status: 200,
			body: `"books":[{"isbn13":"9782014002003","title":"Le meilleur d’Asterix et Obelix - Idéfix","subtitle":"","authors":["René Goscinny","Albert Uderzo"],"publisher":"Editions Albert René","published_date":"","cover_url":"","lookup_count":1}]`,
			mode: ModeISBN, outcome: "ok", matches: 1},
		{name: "no authors answers []", c: s, target: "/search?q=%3Cscript%3E", status: 200, body: `"authors":[]`,
			mode: ModeText, outcome: "ok", matches: 1},
		{name: "too long", c: s, target: "/search?q=" + strings.Repeat("a", 201), status: 400,
			body: `{"error":"invalid_query"}`, outcome: "invalid_query"},
		{name: "invalid text", c: s, target: "/search?q=%FF", status: 400, body: `{"error":"invalid_query"}`, outcome: "invalid_query"},
		{name: "unreadable", c: &fakeCatalog{fail: "each"}, target: "/search?q=dune", status: 503,
			body: `{"error":"temporarily_unavailable"}`, mode: ModeText, outcome: "temporary_failure", hasDetail: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			mux := http.NewServeMux()
			Register(mux, tt.c, slog.New(slog.NewJSONHandler(&logs, nil)))
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.target, nil))

			if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.body) {
				t.Errorf("answer %d %s, want %d containing %s", w.Code, w.Body, tt.status, tt.body)
			}
			for h, want := range map[string]string{"Content-Type": "application/json",
				"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"} {
				if got := w.Header().Get(h); got != want {
					t.Errorf("%s: %q, want %q", h, got, want)
				}
			}
			lines := logLines(t, &logs)
			if len(lines) != 1 {
				t.Fatalf("%d log lines, want 1", len(lines))
			}
			l := lines[0]
			if l["msg"] != "search" || l["outcome"] != tt.outcome || l["status"] != float64(tt.status) ||
				l["matches"] != tt.matches || (tt.mode != "" && l["mode"] != tt.mode) {
				t.Errorf("log %v", l)
			}
			if _, ok := l["duration_ms"]; !ok {
				t.Error("log has no duration_ms")
			}
			if _, ok := l["reason_detail"]; ok != tt.hasDetail {
				t.Errorf("reason_detail present %v, want %v", ok, tt.hasDetail)
			}
		})
	}
}

// fetcher answers every lookup with a book of that ISBN.
type fetcher struct{}

func (fetcher) Lookup(_ context.Context, code barcode.Code) (catalog.Book, error) {
	return catalog.Book{ISBN13: code.ISBN13, Title: "Fetched"}, nil
}

// TestQueryNeverLogged is spec 007 FR-012: the search text appears in no log line, whatever
// path the request takes through mimir's handler.
func TestQueryNeverLogged(t *testing.T) {
	s, _ := openStore(t)
	fill(t, s, fixture)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	mux := http.NewServeMux()
	lookup.Register(mux, &lookup.Service{Catalog: s, Fetcher: fetcher{}}, logger)
	Register(mux, s, logger)
	h := guard.New(mux, "8099", logger)

	for _, tc := range []struct {
		target string
		header map[string]string
		status int
	}{
		{target: "/search?q=SECRETMARKER", status: 200},
		{target: "/search?q=SECRETMARKER+idefix", status: 200},
		{target: "/search?q=SECRETMARKER" + strings.Repeat("x", 200), status: 400},
		{target: "/search?q=SECRETMARKER%FF", status: 400},
		{target: "/search?q=SECRETMARKER", header: map[string]string{"Sec-Fetch-Site": "cross-site"}, status: 403},
		{target: "/search?q=SECRETMARKER&x=SECRETMARKER", status: 200},
		{target: "/lookup/9780441013593?q=SECRETMARKER", status: 200},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.target, nil)
		r.Host = "127.0.0.1:8099"
		for k, v := range tc.header {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.target, w.Code, tc.status)
		}
	}
	if n := len(logLines(t, &logs)); n != 7 {
		t.Errorf("%d log lines, want one per request (7)", n)
	}
	if strings.Contains(strings.ToLower(logs.String()), "secretmarker") {
		t.Errorf("the query reached the log:\n%s", logs.String())
	}
}
