package lookup

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
	"github.com/ph/cetautomatix/services/mimir/internal/openlibrary"
)

func newTestMux(c *fakeCatalog, f *fakeFetcher, logs *bytes.Buffer) *http.ServeMux {
	mux := http.NewServeMux()
	Register(mux, newService(c, f), slog.New(slog.NewJSONHandler(logs, nil)))
	return mux
}

// newFallbackMux is newTestMux with Open Library as the fallback (spec 005).
func newFallbackMux(c *fakeCatalog, f, fallback *fakeFetcher, logs *bytes.Buffer) *http.ServeMux {
	mux := http.NewServeMux()
	s := newService(c, f)
	s.Fallback = fallback
	Register(mux, s, slog.New(slog.NewJSONHandler(logs, nil)))
	return mux
}

func get(t *testing.T, mux http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func logLines(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for l := range strings.SplitSeq(strings.TrimSpace(logs.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", l)
		}
		out = append(out, m)
	}
	return out
}

func TestHandlerSuccess(t *testing.T) {
	c := newFakeCatalog()
	f := &fakeFetcher{book: catalog.Book{
		Title: "Nineteen Eighty-Four", Authors: []string{"George Orwell"}, Publisher: "Penguin UK",
		PublishedDate: "2008", PageCount: 384, Language: "en", CoverURL: "https://books.google.com/c",
	}}
	var logs bytes.Buffer
	mux := newTestMux(c, f, &logs)

	w := get(t, mux, http.MethodGet, "/lookup/9780141036144")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type %q", ct)
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"isbn13": "9780141036144", "isbn10": "0141036141", "title": "Nineteen Eighty-Four",
		"subtitle": "", "authors": []any{"George Orwell"}, "publisher": "Penguin UK",
		"published_date": "2008", "page_count": float64(384), "language": "en",
		"cover_url": "https://books.google.com/c", "lookup_count": float64(1),
		"first_seen": "2026-12-13T15:04:05Z", "source": "google_books",
	}
	if len(got) != len(want) {
		t.Errorf("fields %v, want %v", keys(got), keys(want))
	}
	for k, v := range want {
		if !jsonEqual(got[k], v) {
			t.Errorf("%s = %#v, want %#v", k, got[k], v)
		}
	}

	w = get(t, mux, http.MethodGet, "/lookup/0141036141")
	if !strings.Contains(w.Body.String(), `"source":"catalog"`) || !strings.Contains(w.Body.String(), `"lookup_count":2`) {
		t.Errorf("second lookup body %s", w.Body)
	}

	lines := logLines(t, &logs)
	if len(lines) != 2 {
		t.Fatalf("%d log lines, want one per lookup", len(lines))
	}
	if lines[0]["code"] != "9780141036144" || lines[0]["outcome"] != "fetched" || lines[0]["source"] != "google_books" ||
		lines[0]["status"] != float64(200) {
		t.Errorf("log %v", lines[0])
	}
	if _, ok := lines[0]["duration_ms"]; !ok {
		t.Error("log has no duration_ms")
	}
	if lines[1]["outcome"] != "catalog_hit" || lines[1]["source"] != "catalog" {
		t.Errorf("log %v", lines[1])
	}
}

func TestHandlerEmptyAuthorsIsList(t *testing.T) {
	c, f := newFakeCatalog(), &fakeFetcher{book: catalog.Book{Title: "T"}}
	var logs bytes.Buffer
	w := get(t, newTestMux(c, f, &logs), http.MethodGet, "/lookup/9780141036144")
	if !strings.Contains(w.Body.String(), `"authors":[]`) {
		t.Errorf("body %s, want authors []", w.Body)
	}
}

func TestHandlerErrors(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		catalogErr  error
		fetchErr    error
		status      int
		code        string
		wantFetched bool
	}{
		{name: "invalid", path: "/lookup/12345", status: 400, code: "invalid_code"},
		{name: "33 characters", path: "/lookup/978014103614400000000000000000000", status: 400, code: "invalid_code"},
		{name: "not supported", path: "/lookup/883929247318", status: 422, code: "not_supported"},
		{name: "EAN-13 not a book", path: "/lookup/4006381333931", status: 422, code: "not_supported"},
		{name: "not found", path: "/lookup/9790999999997", fetchErr: googlebooks.ErrNotFound, status: 404, code: "not_found", wantFetched: true},
		{name: "google books unavailable", path: "/lookup/9780141036144", fetchErr: googlebooks.ErrUnavailable, status: 503, code: "temporarily_unavailable", wantFetched: true},
		{name: "catalog error", path: "/lookup/9780141036144", catalogErr: errors.New("disk I/O error"), status: 503, code: "temporarily_unavailable"},
		{name: "key rejected", path: "/lookup/9780141036144", fetchErr: googlebooks.ErrRejected, status: 500, code: "internal_error", wantFetched: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newFakeCatalog(), orwellFetcher()
			c.err, f.err = tc.catalogErr, tc.fetchErr
			var logs bytes.Buffer
			w := get(t, newTestMux(c, f, &logs), http.MethodGet, tc.path)
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d", w.Code, tc.status)
			}
			if ct := w.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type %q", ct)
			}
			var body map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body) != 1 || body["error"] != tc.code {
				t.Errorf("body %s, want {\"error\":%q}", w.Body, tc.code)
			}
			if fetched := f.calls > 0; fetched != tc.wantFetched {
				t.Errorf("Google Books called = %v, want %v", fetched, tc.wantFetched)
			}
			if c.writes != 0 {
				t.Errorf("%d catalog writes, want 0", c.writes)
			}
			lines := logLines(t, &logs)
			if len(lines) != 1 {
				t.Fatalf("%d log lines, want 1", len(lines))
			}
			if lines[0]["status"] != float64(tc.status) || lines[0]["outcome"] == "" {
				t.Errorf("log %v", lines[0])
			}
			if tc.status >= 500 || tc.status == 404 {
				if _, ok := lines[0]["reason_detail"]; !ok {
					t.Errorf("failure log has no reason_detail: %v", lines[0])
				}
			}
		})
	}
}

func TestHandlerLogsSanitizedInvalidInput(t *testing.T) {
	var logs bytes.Buffer
	get(t, newTestMux(newFakeCatalog(), orwellFetcher(), &logs), http.MethodGet, "/lookup/ab%0Acd%1B")
	lines := logLines(t, &logs)
	if len(lines) != 1 || lines[0]["code"] != "abcd" {
		t.Errorf("log code %v, want control characters removed", lines[0]["code"])
	}
}

func TestHandlerMethodAndPath(t *testing.T) {
	var logs bytes.Buffer
	mux := newTestMux(newFakeCatalog(), orwellFetcher(), &logs)
	if w := get(t, mux, http.MethodPost, "/lookup/9780141036144"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status %d, want 405", w.Code)
	}
	c := newFakeCatalog()
	head := newTestMux(c, orwellFetcher(), &logs)
	w := get(t, head, http.MethodHead, "/lookup/9780141036144")
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET" {
		t.Errorf("HEAD status %d Allow %q, want 405 GET", w.Code, w.Header().Get("Allow"))
	}
	if c.writes != 0 {
		t.Errorf("HEAD made %d catalog writes, want 0", c.writes)
	}
	if w := get(t, mux, http.MethodGet, "/other"); w.Code != http.StatusNotFound {
		t.Errorf("GET /other status %d, want 404", w.Code)
	}
}

func keys(m map[string]any) []string {
	var k []string
	for key := range m {
		k = append(k, key)
	}
	return k
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func TestHandlerFailureLogsSourceAndISBN(t *testing.T) {
	tests := []struct {
		name, path, wantSource string
		catalogErr, fetchErr   error
	}{
		{name: "google books down", path: "/lookup/0141036141", fetchErr: googlebooks.ErrUnavailable, wantSource: "google_books"},
		{name: "catalog down", path: "/lookup/978-0-14-103614-4", catalogErr: errors.New("disk I/O error"), wantSource: "catalog"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newFakeCatalog(), orwellFetcher()
			c.err, f.err = tc.catalogErr, tc.fetchErr
			var logs bytes.Buffer
			get(t, newTestMux(c, f, &logs), http.MethodGet, tc.path)
			l := logLines(t, &logs)[0]
			if l["code"] != "9780141036144" || l["source"] != tc.wantSource {
				t.Errorf("log code %v source %v, want 9780141036144 %s", l["code"], l["source"], tc.wantSource)
			}
		})
	}
}

// TestHandlerFallback checks the answers and log lines when Open Library is consulted (spec 005
// FR-009, FR-012).
func TestHandlerFallback(t *testing.T) {
	asterix := catalog.Book{Title: "Le meilleur d\u2019Asterix et Obelix - Idéfix", Authors: []string{"René Goscinny"}}
	tests := []struct {
		name        string
		fallbackErr error
		status      int
		code        string // error code, "" on success
		wantOL      string // open_library log attribute
		wantOutcome string
	}{
		{name: "found", status: 200, wantOL: "found", wantOutcome: "fetched"},
		{name: "not found", fallbackErr: openlibrary.ErrNotFound, status: 404, code: "not_found", wantOL: "not_found", wantOutcome: "not_found"},
		{name: "unavailable", fallbackErr: openlibrary.ErrUnavailable, status: 503, code: "temporarily_unavailable", wantOL: "unavailable", wantOutcome: "temporary_failure"},
		{name: "other error", fallbackErr: errors.New("boom"), status: 503, code: "temporarily_unavailable", wantOL: "unavailable", wantOutcome: "temporary_failure"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := newFakeCatalog()
			gb := &fakeFetcher{err: googlebooks.ErrNotFound}
			ol := &fakeFetcher{book: asterix, err: tc.fallbackErr}
			var logs bytes.Buffer
			w := get(t, newFallbackMux(c, gb, ol, &logs), http.MethodGet, "/lookup/9782014002003")
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d (body %s)", w.Code, tc.status, w.Body)
			}
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.code != "" && body["error"] != tc.code {
				t.Errorf("body %s, want error %s", w.Body, tc.code)
			}
			if tc.code == "" && (body["source"] != "open_library" || body["title"] != asterix.Title || body["lookup_count"] != float64(1)) {
				t.Errorf("body %s", w.Body)
			}
			if tc.code != "" && c.writes != 0 {
				t.Errorf("%d catalog writes after a failure, want 0", c.writes)
			}
			l := logLines(t, &logs)[0]
			if l["open_library"] != tc.wantOL || l["outcome"] != tc.wantOutcome || l["source"] != "open_library" {
				t.Errorf("log %v, want open_library=%s outcome=%s source=open_library", l, tc.wantOL, tc.wantOutcome)
			}
		})
	}

	t.Run("not consulted", func(t *testing.T) {
		var logs bytes.Buffer
		ol := &fakeFetcher{book: asterix}
		mux := newFallbackMux(newFakeCatalog(), orwellFetcher(), ol, &logs)
		get(t, mux, http.MethodGet, "/lookup/9780141036144") // Google Books hit
		get(t, mux, http.MethodGet, "/lookup/9780141036144") // catalog hit
		for _, l := range logLines(t, &logs) {
			if _, ok := l["open_library"]; ok {
				t.Errorf("log %v has open_library though it wasn't consulted", l)
			}
		}
		if ol.calls != 0 {
			t.Errorf("Open Library called %d times", ol.calls)
		}
	})
}
