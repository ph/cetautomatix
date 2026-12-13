package openlibrary

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

// fakeOL serves Books API answers from a map keyed by "<bibkey> <jscmd>" and records requests.
type fakeOL struct {
	mu      sync.Mutex
	answers map[string]func(w http.ResponseWriter, r *http.Request)
	reqs    []*http.Request
}

func (f *fakeOL) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r)
	h := f.answers[r.URL.Query().Get("bibkeys")+" "+r.URL.Query().Get("jscmd")]
	f.mu.Unlock()
	if h == nil {
		_, _ = w.Write([]byte("{}"))
		return
	}
	h(w, r)
}

func (f *fakeOL) requests() []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reqs)
}

func body(s string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(s)) }
}

func file(t *testing.T, name string) func(http.ResponseWriter, *http.Request) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", filepath.Base(name)))
	if err != nil {
		t.Fatal(err)
	}
	return body(string(b))
}

func status(code int) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

// edition answers a jscmd=details request for bibkey with the given edition JSON.
func editionJSON(bibkey, details string) string {
	return fmt.Sprintf(`{%q: {"details": %s}}`, bibkey, details)
}

func newClient(t *testing.T, answers map[string]func(http.ResponseWriter, *http.Request)) (*Client, *fakeOL) {
	t.Helper()
	f := &fakeOL{answers: answers}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, HTTP: srv.Client(), interval: time.Millisecond}, f
}

func code(t *testing.T, s string) barcode.Code {
	t.Helper()
	c, err := barcode.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLookupRecorded(t *testing.T) {
	t.Run("9782014002003, authors from the work", func(t *testing.T) {
		c, f := newClient(t, map[string]func(http.ResponseWriter, *http.Request){
			"ISBN:9782014002003 details": file(t, "details-9782014002003.json"),
			"ISBN:9782014002003 data":    file(t, "data-9782014002003.json"),
		})
		b, err := c.Lookup(t.Context(), code(t, "9782014002003"))
		if err != nil {
			t.Fatal(err)
		}
		want := catalog.Book{
			ISBN13: "9782014002003", ISBN10: "2014002002",
			Title:         "Le meilleur d’Asterix et Obelix - Idéfix",
			Authors:       []string{"René Goscinny", "Albert Uderzo"},
			Publisher:     "Editions Albert René",
			PublishedDate: "2015",
			CoverURL:      "https://covers.openlibrary.org/b/id/14569827-M.jpg",
		}
		if !equal(b, want) {
			t.Errorf("book = %+v\nwant   %+v", b, want)
		}
		reqs := f.requests()
		if len(reqs) != 2 || reqs[0].URL.Query().Get("jscmd") != "details" || reqs[1].URL.Query().Get("jscmd") != "data" {
			t.Errorf("requests = %v, want details then data", queries(reqs))
		}
	})
	t.Run("9782070612758, everything in the edition", func(t *testing.T) {
		c, f := newClient(t, map[string]func(http.ResponseWriter, *http.Request){
			"ISBN:9782070612758 details": file(t, "details-9782070612758.json"),
		})
		b, err := c.Lookup(t.Context(), code(t, "9782070612758"))
		if err != nil {
			t.Fatal(err)
		}
		if b.Title != "Le Petit Prince" || b.Language != "fr" || b.PageCount != 120 ||
			!slices.Equal(b.Authors, []string{"Antoine de Saint-Exupéry"}) || b.Publisher != "Editions Gallimard" {
			t.Errorf("book = %+v", b)
		}
		if n := len(f.requests()); n != 1 {
			t.Errorf("%d requests, want 1", n)
		}
	})
}

func equal(a, b catalog.Book) bool {
	return a.ISBN13 == b.ISBN13 && a.ISBN10 == b.ISBN10 && a.Title == b.Title && a.Subtitle == b.Subtitle &&
		slices.Equal(a.Authors, b.Authors) && a.Publisher == b.Publisher && a.PublishedDate == b.PublishedDate &&
		a.PageCount == b.PageCount && a.Language == b.Language && a.CoverURL == b.CoverURL
}

func queries(reqs []*http.Request) []string {
	var out []string
	for _, r := range reqs {
		out = append(out, r.URL.RawQuery)
	}
	return out
}

func TestLookupCases(t *testing.T) {
	const isbn = "9780804429573"
	key := "ISBN:" + isbn
	ok := `"title": "T", "isbn_13": ["9780804429573"], "authors": [{"name": "A"}]`
	tests := []struct {
		name     string
		answers  map[string]func(http.ResponseWriter, *http.Request)
		wantErr  error
		check    func(t *testing.T, b catalog.Book)
		wantReqs int
	}{
		{name: "no entry", wantErr: ErrNotFound, wantReqs: 1},
		{name: "redirect followed once", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details":    body(editionJSON(key, `{"type": {"key": "/type/redirect"}, "location": "/books/OL1M"}`)),
			"OLID:OL1M details": body(editionJSON("OLID:OL1M", `{`+ok+`}`)),
		}, check: func(t *testing.T, b catalog.Book) {
			if b.Title != "T" {
				t.Errorf("title %q", b.Title)
			}
		}, wantReqs: 2},
		{name: "redirect to a redirect", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details":    body(editionJSON(key, `{"type": {"key": "/type/redirect"}, "location": "/books/OL1M"}`)),
			"OLID:OL1M details": body(editionJSON("OLID:OL1M", `{"type": {"key": "/type/redirect"}, "location": "/books/OL2M"}`)),
		}, wantErr: ErrNotFound, wantReqs: 2},
		{name: "deleted", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"type": {"key": "/type/delete"}, "title": "T"}`)),
		}, wantErr: ErrNotFound, wantReqs: 1},
		{name: "another ISBN", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"title": "T", "isbn_13": ["9780000000001"]}`)),
		}, wantErr: ErrNotFound, wantReqs: 1},
		{name: "no ISBN listed", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"title": "T", "authors": [{"name": "A"}]}`)),
		}, wantReqs: 1},
		{name: "ISBN-10 with x", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"title": "T", "isbn_10": ["080442957x"], "authors": [{"name": "A"}]}`)),
		}, wantReqs: 1},
		{name: "no title", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"title": " ", "isbn_13": ["9780804429573"]}`)),
		}, wantErr: ErrUnavailable, wantReqs: 1},
		{name: "429", answers: map[string]func(http.ResponseWriter, *http.Request){key + " details": status(429)}, wantErr: ErrUnavailable, wantReqs: 1},
		{name: "500", answers: map[string]func(http.ResponseWriter, *http.Request){key + " details": status(500)}, wantErr: ErrUnavailable, wantReqs: 1},
		{name: "404", answers: map[string]func(http.ResponseWriter, *http.Request){key + " details": status(404)}, wantErr: ErrUnavailable, wantReqs: 1},
		{name: "malformed", answers: map[string]func(http.ResponseWriter, *http.Request){key + " details": body(`{"ISBN:`)}, wantErr: ErrUnavailable, wantReqs: 1},
		{name: "wrong shape", answers: map[string]func(http.ResponseWriter, *http.Request){key + " details": body(editionJSON(key, `{"title": 5}`))}, wantErr: ErrUnavailable, wantReqs: 1},
		{name: "too large", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"title": "`+strings.Repeat("a", maxBody)+`"}`)),
		}, wantErr: ErrUnavailable, wantReqs: 1},
		{name: "no cover", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{`+ok+`, "covers": [-1]}`)),
		}, check: func(t *testing.T, b catalog.Book) {
			if b.CoverURL != "" {
				t.Errorf("cover %q", b.CoverURL)
			}
		}, wantReqs: 1},
		{name: "12 authors with duplicates", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"title": "T", "authors": [
				{"name": "A1"}, {"name": "A2"}, {"name": "A1"}, {"name": "A3"}, {"name": "A4"}, {"name": "A2"},
				{"name": "A5"}, {"name": "A6"}, {"name": "A7"}, {"name": "A8"}, {"name": "A9"}, {"name": "A10"}, {"name": "A11"}]}`)),
		}, check: func(t *testing.T, b catalog.Book) {
			want := []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "A9", "A10"}
			if !slices.Equal(b.Authors, want) {
				t.Errorf("authors %v", b.Authors)
			}
		}, wantReqs: 1},
		{name: "authors request fails", answers: map[string]func(http.ResponseWriter, *http.Request){
			key + " details": body(editionJSON(key, `{"title": "T"}`)),
			key + " data":    status(500),
		}, check: func(t *testing.T, b catalog.Book) {
			if b.Title != "T" || len(b.Authors) != 0 {
				t.Errorf("book %+v", b)
			}
		}, wantReqs: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, f := newClient(t, tt.answers)
			b, err := c.Lookup(t.Context(), code(t, isbn))
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("err = %v", err)
			}
			if tt.check != nil {
				tt.check(t, b)
			}
			if b.ISBN13 != "" && (b.ISBN13 != isbn || b.ISBN10 != "080442957X") {
				t.Errorf("ISBNs %s %s, want the scanned code's", b.ISBN13, b.ISBN10)
			}
			if n := len(f.requests()); n != tt.wantReqs {
				t.Errorf("%d requests %v, want %d", n, queries(f.requests()), tt.wantReqs)
			}
		})
	}
}

func TestRequests(t *testing.T) {
	for _, tt := range []struct {
		contact, agent string
	}{
		{"", "mimir (cetautomatix)"},
		{"me@example.org", "mimir (cetautomatix; me@example.org)"},
	} {
		c, f := newClient(t, map[string]func(http.ResponseWriter, *http.Request){
			"ISBN:9782014002003 details": file(t, "details-9782014002003.json"),
			"ISBN:9782014002003 data":    file(t, "data-9782014002003.json"),
		})
		c.Contact = tt.contact
		if _, err := c.Lookup(t.Context(), code(t, "9782014002003")); err != nil {
			t.Fatal(err)
		}
		for _, r := range f.requests() {
			if r.URL.Path != "/api/books" {
				t.Errorf("path %q", r.URL.Path)
			}
			q := r.URL.Query()
			if len(q) != 3 || q.Get("format") != "json" || q.Get("bibkeys") != "ISBN:9782014002003" {
				t.Errorf("query %q", r.URL.RawQuery)
			}
			if ua := r.Header.Get("User-Agent"); ua != tt.agent {
				t.Errorf("User-Agent %q, want %q", ua, tt.agent)
			}
			for _, h := range []string{"Cookie", "Authorization"} {
				if r.Header.Get(h) != "" {
					t.Errorf("%s header sent", h)
				}
			}
		}
	}
}

func TestValidateContact(t *testing.T) {
	for _, tt := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"  me@example.org ", "me@example.org", true},
		{"+33 6 12 34 56 78", "+33 6 12 34 56 78", true},
		{strings.Repeat("a", 254), strings.Repeat("a", 254), true},
		{strings.Repeat("a", 255), "", false},
		{"a)b", "", false},
		{"a(b", "", false},
		{"a;b", "", false},
		{"a\nb", "", false},
		{"a\x00b", "", false},
	} {
		got, err := ValidateContact(tt.in)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("ValidateContact(%q) = %q, %v", tt.in, got, err)
		}
		if err != nil && tt.in != "" && strings.Contains(err.Error(), tt.in) {
			t.Errorf("error %q holds the value", err)
		}
	}
}

func TestSharedFetch(t *testing.T) {
	release := make(chan struct{})
	c, f := newClient(t, map[string]func(http.ResponseWriter, *http.Request){
		"ISBN:9782014002003 details": func(w http.ResponseWriter, r *http.Request) {
			<-release
			file(t, "details-9782014002003.json")(w, r)
		},
		"ISBN:9782014002003 data": file(t, "data-9782014002003.json"),
	})
	var wg sync.WaitGroup
	books := make(chan catalog.Book, 100)
	for range 100 {
		wg.Go(func() {
			b, err := c.Lookup(t.Context(), code(t, "9782014002003"))
			if err != nil {
				t.Error(err)
			}
			books <- b
		})
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()
	close(books)
	details := 0
	for _, r := range f.requests() {
		if r.URL.Query().Get("jscmd") == "details" {
			details++
		}
	}
	if details != 1 {
		t.Errorf("%d details requests, want 1", details)
	}
	for b := range books {
		if b.Title != "Le meilleur d’Asterix et Obelix - Idéfix" {
			t.Errorf("book %+v", b)
		}
	}
}

// TestGivesUp checks the time limits: a silent Open Library ends the lookup within Budget, and a
// lookup whose turn at the gate would come after its deadline sends nothing (T021).
func TestGivesUp(t *testing.T) {
	t.Run("silent server", func(t *testing.T) {
		stop := make(chan struct{})
		c, _ := newClient(t, map[string]func(http.ResponseWriter, *http.Request){
			"ISBN:9782014002003 details": func(_ http.ResponseWriter, r *http.Request) {
				select {
				case <-r.Context().Done():
				case <-stop:
				}
			},
		})
		defer close(stop)
		c.Timeout, c.Budget = 150*time.Millisecond, 200*time.Millisecond
		start := time.Now()
		_, err := c.Lookup(t.Context(), code(t, "9782014002003"))
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("turn after deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var sent int
			c := &Client{BaseURL: "http://openlibrary.invalid", interval: 10 * time.Second,
				HTTP: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
					sent++
					return nil, errors.New("no network in this test")
				})}}
			c.Timeout, c.Budget = time.Second, 2*time.Second
			_, _ = c.Lookup(t.Context(), code(t, "9782014002003")) // takes the first turn
			start := time.Now()
			_, err := c.Lookup(t.Context(), code(t, "9780441013593"))
			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("err = %v, want ErrUnavailable", err)
			}
			if sent != 1 || time.Since(start) != 0 {
				t.Errorf("sent %d requests, waited %v; want 1 and 0", sent, time.Since(start))
			}
		})
	})
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
