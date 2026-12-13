package search

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/lookup"
)

// isbn13 makes a valid ISBN-13 from a number.
func isbn13(prefix string, n int) string {
	d := fmt.Sprintf("%s%09d", prefix, n)
	sum := 0
	for i, c := range d {
		v := int(c - '0')
		if i%2 == 1 {
			v *= 3
		}
		sum += v
	}
	return d + string(rune('0'+(10-sum%10)%10))
}

// fill10k stores 10,000 books, like the catalog SC-001 and SC-009 talk about. It writes them in
// one transaction through its own connection: one commit per book takes 20 s under -race.
func fill10k(tb testing.TB, path string) {
	tb.Helper()
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		tb.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		tb.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }() // after Commit, a no-op
	for i := range 10000 {
		title := fmt.Sprintf("Title number %d", i)
		if i%1000 == 0 {
			title = "Astérix numéro " + fmt.Sprint(i)
		}
		authors := fmt.Sprintf(`["Author %d","Second Author"]`, i%500)
		at := t0.Add(time.Duration(i) * time.Second).Format(time.RFC3339Nano)
		if _, err := tx.ExecContext(ctx, `INSERT INTO books (isbn13, isbn10, title, subtitle, authors,
			publisher, published_date, page_count, language, cover_url, lookup_count, first_seen, last_looked_up)
			VALUES (?, '', ?, 'A subtitle', ?, ?, '', 0, '', 'https://example.org/cover.jpg', 1, ?, ?)`,
			isbn13("978", i), title, authors, fmt.Sprintf("Publisher %d", i%50), at, at); err != nil {
			tb.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		tb.Fatal(err)
	}
}

// TestLookupsUnaffectedBySearch is spec 007 SC-009: with 10 searches a second running against
// 10,000 books, every lookup still succeeds, and each catalog hit answers within spec 001's 1 s.
func TestLookupsUnaffectedBySearch(t *testing.T) {
	if testing.Short() {
		t.Skip("load test")
	}
	s, path := openStore(t)
	fill10k(t, path)
	reader, err := catalog.OpenReadOnly(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	discard := slog.New(slog.NewJSONHandler(io.Discard, nil))
	mux := http.NewServeMux()
	lookup.Register(mux, &lookup.Service{Catalog: s, Fetcher: fetcher{}}, discard)
	Register(mux, reader, discard) // as main wires it
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	// 10 searches a second, each in its own goroutine so the rate holds even when a search is
	// slow (as under the race detector).
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	searches := 0
	wg.Go(func() {
		queries := []string{"title number 42", "author 7 second", "asterix", "9780000000002", "", "zzzz"}
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for i := 0; ; i++ {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			searches++
			q := queries[i%len(queries)]
			wg.Go(func() {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/search?q="+url.QueryEscape(q), nil)
				if err != nil {
					t.Error(err)
					return
				}
				resp, err := http.DefaultClient.Do(req)
				if ctx.Err() != nil {
					return // the measurement is over; searches still running are cancelled
				}
				if err != nil {
					t.Errorf("search: %v", err)
					return
				}
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("search: status %d", resp.StatusCode)
				}
			})
		}
	})

	lookupOnce := func(code string) time.Duration {
		start := time.Now()
		resp, err := http.Get(srv.URL + "/lookup/" + code)
		if err != nil {
			t.Fatalf("lookup %s: %v", code, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("lookup %s: status %d", code, resp.StatusCode)
		}
		return time.Since(start)
	}
	deadline := time.Now().Add(5 * time.Second)
	var slowest time.Duration
	for i := 0; i < 50 || time.Now().Before(deadline); i++ {
		lookupOnce(isbn13("979", i))                 // new: fetched and stored
		d := lookupOnce(isbn13("978", (i*37)%10000)) // already in the catalog
		slowest = max(slowest, d)
		if d > time.Second {
			t.Errorf("catalog hit took %v, want under 1 s", d)
		}
		time.Sleep(50 * time.Millisecond)
	}
	stop()
	wg.Wait()
	if searches < 40 {
		t.Errorf("only %d searches ran", searches)
	}
	t.Logf("%d searches; slowest catalog-hit lookup %v", searches, slowest)
}

// BenchmarkSearch10k measures SC-001's search over 10,000 books.
func BenchmarkSearch10k(b *testing.B) {
	s, path := openStore(b)
	fill10k(b, path)
	for _, q := range []string{"asterix", "author 7 second", "9780000000002"} {
		b.Run(q, func(b *testing.B) {
			for b.Loop() {
				if _, err := Run(context.Background(), s, q); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
