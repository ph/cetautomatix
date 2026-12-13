package scan

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/mimirtest"
	"github.com/ph/cetautomatix/services/mimir/client"
)

func newClient(t *testing.T, port int) *client.ClientWithResponses {
	t.Helper()
	c, err := NewClient(port)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"  9780141036144\t": "9780141036144", "   ": "", "q": "q"} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupContractAnswers(t *testing.T) {
	srv := mimirtest.NewServer(t)
	c := newClient(t, srv.Port)
	tests := []struct {
		name   string
		code   string
		reason Reason // "" means a book
		status int
	}{
		{"book", mimirtest.Book, "", 0},
		{"invalid code", mimirtest.InvalidCode, Invalid, 400},
		{"not a book", mimirtest.NotABook, NotBook, 422},
		{"not found", mimirtest.Missing, NotFound, 404},
		{"unavailable", mimirtest.Unavailable, Unavailable, 503},
		{"service error", mimirtest.Broken, ServiceError, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Lookup(context.Background(), c, tt.code)
			if r.Code != tt.code {
				t.Errorf("Code = %q, want %q", r.Code, tt.code)
			}
			if (r.Book != nil) == (r.Failure != nil) {
				t.Fatalf("want exactly one of Book and Failure, got %+v", r)
			}
			if tt.reason == "" {
				if !r.Found() || r.Book.Title != "Nineteen Eighty-Four" || r.Book.Source != client.Catalog {
					t.Fatalf("want the example book, got %+v", r)
				}
				return
			}
			if r.Failure.Reason != tt.reason || r.Failure.Status != tt.status {
				t.Errorf("Failure = %+v, want %s/%d", *r.Failure, tt.reason, tt.status)
			}
		})
	}
}

func TestLookupWithoutAnswer(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	t.Cleanup(slow.Close)
	teapot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(teapot.Close)
	notJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("not json"))
	}))
	t.Cleanup(notJSON.Close)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name   string
		ctx    context.Context
		port   int
		reason Reason
		status int
	}{
		{"nothing listening", context.Background(), mimirtest.ClosedPort(t), Unreachable, 0},
		{"no answer in time", context.Background(), portOf(t, slow), Timeout, 0},
		{"cancelled", cancelled, portOf(t, slow), Cancelled, 0},
		{"unknown status", context.Background(), portOf(t, teapot), Unexpected, 418},
		{"body not JSON", context.Background(), portOf(t, notJSON), Unexpected, 0},
	}
	old := lookupTimeout
	lookupTimeout = 200 * time.Millisecond
	t.Cleanup(func() { lookupTimeout = old })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()
			r := Lookup(tt.ctx, newClient(t, tt.port), mimirtest.Book)
			if r.Failure == nil || r.Failure.Reason != tt.reason || r.Failure.Status != tt.status {
				t.Fatalf("got %+v (failure %+v), want %s/%d", r, r.Failure, tt.reason, tt.status)
			}
			if d := time.Since(start); d > 2*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
}

func TestLookupTooLongIsNotSent(t *testing.T) {
	srv := mimirtest.NewServer(t)
	code := strings.Repeat("1", MaxLen+1)
	r := Lookup(context.Background(), newClient(t, srv.Port), code)
	if r.Failure == nil || r.Failure.Reason != Invalid {
		t.Fatalf("got %+v, want invalid", r)
	}
	if got := srv.Requests(); len(got) != 0 {
		t.Errorf("mimir received %v, want nothing", got)
	}
	if r := Lookup(context.Background(), newClient(t, srv.Port), code[:MaxLen]); r.Failure == nil || r.Failure.Status != 404 {
		t.Errorf("a %d-byte code should be sent, got %+v", MaxLen, r.Failure)
	}
}

func TestMessagesArePlain(t *testing.T) {
	reasons := []Reason{Invalid, NotBook, NotFound, Unavailable, ServiceError, Unreachable, Timeout, Cancelled, Unexpected}
	want := map[Reason]string{
		Unavailable:  "try again later",
		ServiceError: "check mimir's log or its Google Books key",
		Unreachable:  "mimir is not reachable on 127.0.0.1:8080",
		Timeout:      "within 10 s",
	}
	for _, r := range reasons {
		for _, status := range []int{0, 418} {
			msg := Failure{Reason: r, Status: status}.Message(8080)
			if msg == "" {
				t.Errorf("%s: empty message", r)
			}
			for _, raw := range []string{"dial tcp", "context deadline", "EOF", "json:", "connection refused"} {
				if strings.Contains(msg, raw) {
					t.Errorf("%s: message %q contains raw error text %q", r, msg, raw)
				}
			}
			if w, ok := want[r]; ok && !strings.Contains(msg, w) {
				t.Errorf("%s: message %q lacks %q", r, msg, w)
			}
		}
	}
	if got := (Failure{Reason: Unexpected, Status: 418}).Message(1); got != "unexpected answer from mimir (HTTP 418)" {
		t.Errorf("unexpected with status: %q", got)
	}
}

func TestRow(t *testing.T) {
	book := &client.Book{Title: "Nineteen Eighty-Four", Authors: []string{"George Orwell"}, LookupCount: 3, Source: client.Catalog}
	fresh := &client.Book{Title: "Dune", LookupCount: 1, Source: client.GoogleBooks}
	tests := []struct {
		name  string
		r     Result
		width int
		want  string
	}{
		{"book", Result{Code: "9780141036144", Book: book}, 0,
			"✓ 9780141036144  Nineteen Eighty-Four — George Orwell  ·  #3  ·  in catalog"},
		{"new book without authors", Result{Code: "9780441013593", Book: fresh}, 0,
			"✓ 9780441013593  Dune  ·  #1  ·  new"},
		{"new book from Open Library", Result{Code: "9782014002003", Book: &client.Book{Title: "Idéfix", Authors: []string{"René Goscinny"}, LookupCount: 1, Source: client.OpenLibrary}}, 0,
			"✓ 9782014002003  Idéfix — René Goscinny  ·  #1  ·  new"},
		{"untitled", Result{Code: "1", Book: &client.Book{LookupCount: 1, Source: client.Catalog}}, 0,
			"✓ 1  (untitled)  ·  #1  ·  in catalog"},
		{"failure", Result{Code: "123", Failure: &Failure{Reason: Invalid}}, 0,
			"✗ 123  not a valid barcode"},
		{"book cut to width", Result{Code: "9780141036144", Book: book}, 55,
			"✓ 9780141036144  Nineteen Eighty…  ·  #3  ·  in catalog"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Row(tt.r, 8080, tt.width); got != tt.want {
				t.Errorf("Row =\n %q\nwant\n %q", got, tt.want)
			}
		})
	}
	for _, w := range []int{10, 30, 40} {
		for _, r := range []Result{{Code: "9780141036144", Book: book}, {Code: "9780141036144", Failure: &Failure{Reason: Unreachable}}} {
			row := Row(r, 8080, w)
			if n := utf8.RuneCountInString(row); n > w || !strings.HasSuffix(row, "…") {
				t.Errorf("width %d: %q is %d runes", w, row, n)
			}
		}
	}
}

func TestSummary(t *testing.T) {
	if got := Summary(3, 2, 1); got != "scanned 3 · found 2 · failed 1" {
		t.Errorf("Summary = %q", got)
	}
}

func portOf(t *testing.T, s *httptest.Server) int {
	t.Helper()
	return s.Listener.Addr().(*net.TCPAddr).Port
}

func TestLookupSendsInnerSpacesAndHyphens(t *testing.T) {
	srv := mimirtest.NewServer(t)
	c := newClient(t, srv.Port)
	for _, code := range []string{"978-0-14-103614-4", "978 0141 036144"} {
		Lookup(context.Background(), c, Normalize("  "+code+" "))
		if got := srv.Requests(); len(got) != 1 || got[0] != code {
			t.Errorf("sent %q, want exactly %q", got, code)
		}
	}
}
