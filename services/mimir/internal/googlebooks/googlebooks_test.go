package googlebooks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

const testKey = "test-key-123"

var orwellCode = barcode.Code{Kind: barcode.Book, ISBN13: "9780141036144", ISBN10: "0141036141"}

const orwellJSON = `{
  "totalItems": 2,
  "items": [
    {"volumeInfo": {"title": "Wrong Book", "industryIdentifiers": [{"type": "ISBN_13", "identifier": "9780000000002"}]}},
    {"volumeInfo": {
      "title": "Nineteen Eighty-Four",
      "subtitle": "A Novel",
      "authors": ["George Orwell"],
      "publisher": "Penguin UK",
      "publishedDate": "2008-05",
      "pageCount": 384,
      "language": "en",
      "industryIdentifiers": [{"type": "ISBN_10", "identifier": "0141036141"}, {"type": "ISBN_13", "identifier": "9780141036144"}],
      "imageLinks": {"smallThumbnail": "http://books.google.com/small", "thumbnail": "http://books.google.com/thumb"}
    }}
  ]
}`

func newClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, APIKey: testKey, HTTP: srv.Client()}
}

func respond(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestLookup(t *testing.T) {
	t.Run("request carries the ISBN and the key in a header only", func(t *testing.T) {
		var got *http.Request
		c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
			got = r
			respond(http.StatusOK, orwellJSON)(w, r)
		})
		if _, err := c.Lookup(context.Background(), orwellCode); err != nil {
			t.Fatal(err)
		}
		if got.Method != http.MethodGet || got.URL.Path != "/books/v1/volumes" {
			t.Errorf("request %s %s", got.Method, got.URL.Path)
		}
		if q := got.URL.Query().Get("q"); q != "isbn:9780141036144" {
			t.Errorf("q = %q", q)
		}
		if k := got.Header.Get("X-Goog-Api-Key"); k != testKey {
			t.Errorf("X-Goog-Api-Key = %q", k)
		}
		if strings.Contains(got.URL.String(), testKey) {
			t.Errorf("key in URL %s", got.URL)
		}
	})

	t.Run("picks the item listing the ISBN and maps every field", func(t *testing.T) {
		c := newClient(t, respond(http.StatusOK, orwellJSON))
		got, err := c.Lookup(context.Background(), orwellCode)
		if err != nil {
			t.Fatal(err)
		}
		want := catalog.Book{
			ISBN13: "9780141036144", ISBN10: "0141036141",
			Title: "Nineteen Eighty-Four", Subtitle: "A Novel", Authors: []string{"George Orwell"},
			Publisher: "Penguin UK", PublishedDate: "2008-05", PageCount: 384, Language: "en",
			CoverURL: "https://books.google.com/thumb",
		}
		if got.Title != want.Title || got.Subtitle != want.Subtitle || got.Publisher != want.Publisher ||
			got.PublishedDate != want.PublishedDate || got.PageCount != want.PageCount ||
			got.Language != want.Language || got.CoverURL != want.CoverURL ||
			got.ISBN13 != want.ISBN13 || got.ISBN10 != want.ISBN10 ||
			len(got.Authors) != 1 || got.Authors[0] != "George Orwell" {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	})

	t.Run("first of several matching items wins", func(t *testing.T) {
		id := `"industryIdentifiers":[{"type":"ISBN_13","identifier":"9780141036144"}]`
		c := newClient(t, respond(http.StatusOK, `{"totalItems":2,"items":[{"volumeInfo":{"title":"First",`+id+`}},{"volumeInfo":{"title":"Second",`+id+`}}]}`))
		got, err := c.Lookup(context.Background(), orwellCode)
		if err != nil || got.Title != "First" {
			t.Fatalf("got %q, %v; want First", got.Title, err)
		}
	})

	t.Run("matches on ISBN-10 when the item lists only that", func(t *testing.T) {
		c := newClient(t, respond(http.StatusOK, `{"totalItems":1,"items":[{"volumeInfo":{"title":"T","industryIdentifiers":[{"type":"ISBN_10","identifier":"0141036141"}]}}]}`))
		got, err := c.Lookup(context.Background(), orwellCode)
		if err != nil || got.Title != "T" {
			t.Fatalf("got %+v, %v", got, err)
		}
	})

	covers := []struct {
		name, links, want string
	}{
		{name: "falls back to smallThumbnail", links: `{"smallThumbnail":"http://x/small"}`, want: "https://x/small"},
		{name: "keeps https", links: `{"thumbnail":"https://x/t"}`, want: "https://x/t"},
		{name: "no image links", links: `{}`, want: ""},
		{name: "drops non-http links", links: `{"thumbnail":"ftp://x/t"}`, want: ""},
	}
	for _, tc := range covers {
		t.Run("cover "+tc.name, func(t *testing.T) {
			body := `{"totalItems":1,"items":[{"volumeInfo":{"title":"T","industryIdentifiers":[{"type":"ISBN_13","identifier":"9780141036144"}],"imageLinks":` + tc.links + `}}]}`
			c := newClient(t, respond(http.StatusOK, body))
			got, err := c.Lookup(context.Background(), orwellCode)
			if err != nil {
				t.Fatal(err)
			}
			if got.CoverURL != tc.want {
				t.Errorf("CoverURL = %q, want %q", got.CoverURL, tc.want)
			}
		})
	}
}

func TestLookupErrors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{name: "no items", handler: respond(http.StatusOK, `{"totalItems":0}`), want: ErrNotFound},
		{name: "items for other ISBNs", handler: respond(http.StatusOK, `{"totalItems":1,"items":[{"volumeInfo":{"title":"X","industryIdentifiers":[{"type":"ISBN_13","identifier":"9780000000002"}]}}]}`), want: ErrNotFound},
		{name: "rate limited", handler: respond(http.StatusTooManyRequests, `{"error":{"code":429}}`), want: ErrUnavailable},
		{name: "server error", handler: respond(http.StatusServiceUnavailable, ``), want: ErrUnavailable},
		{name: "bad JSON", handler: respond(http.StatusOK, `{`), want: ErrUnavailable},
		{name: "key rejected 400", handler: respond(http.StatusBadRequest, `{"error":{"message":"API key not valid"}}`), want: ErrRejected},
		{name: "key rejected 401", handler: respond(http.StatusUnauthorized, ``), want: ErrRejected},
		{name: "key rejected 403", handler: respond(http.StatusForbidden, ``), want: ErrRejected},
		{name: "API disabled 403", handler: respond(http.StatusForbidden, `{"error":{"status":"PERMISSION_DENIED","errors":[{"reason":"accessNotConfigured"}]}}`), want: ErrRejected},
		{name: "daily quota 403", handler: respond(http.StatusForbidden, `{"error":{"errors":[{"reason":"dailyLimitExceeded"}]}}`), want: ErrUnavailable},
		{name: "rate limit 403", handler: respond(http.StatusForbidden, `{"error":{"errors":[{"reason":"userRateLimitExceeded"}]}}`), want: ErrUnavailable},
		{name: "resource exhausted 403", handler: respond(http.StatusForbidden, `{"error":{"status":"RESOURCE_EXHAUSTED"}}`), want: ErrUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(t, tc.handler)
			_, err := c.Lookup(context.Background(), orwellCode)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), testKey) {
				t.Errorf("error contains the key: %v", err)
			}
		})
	}

	t.Run("timeout", func(t *testing.T) {
		release := make(chan struct{})
		c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		})
		t.Cleanup(func() { close(release) })
		c.Timeout = 50 * time.Millisecond
		_, err := c.Lookup(context.Background(), orwellCode)
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
	})

	t.Run("connection refused", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close()
		c := &Client{BaseURL: url, APIKey: testKey}
		_, err := c.Lookup(context.Background(), orwellCode)
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		if strings.Contains(err.Error(), testKey) {
			t.Errorf("error contains the key: %v", err)
		}
	})
}
