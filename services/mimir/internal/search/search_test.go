package search

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

var t0 = time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC)

// openStore opens a real catalog in a temporary file.
func openStore(t testing.TB) (*catalog.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mimir.db")
	s, err := catalog.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return s, path
}

// fill stores books, the first one most recently looked up.
func fill(t testing.TB, s *catalog.Store, books []catalog.Book) {
	t.Helper()
	for i, b := range books {
		if _, err := s.InsertOrIncrement(context.Background(), b, t0.Add(-time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
}

// fixture is the SC-002 catalog, most recently looked up first.
var fixture = []catalog.Book{
	{ISBN13: "9782014002003", ISBN10: "2014002002", Title: "Le meilleur d’Asterix et Obelix - Idéfix",
		Authors: []string{"René Goscinny", "Albert Uderzo"}, Publisher: "Editions Albert René"},
	{ISBN13: "9782012101333", Title: "Astérix le Gaulois", Authors: []string{"René Goscinny", "Albert Uderzo"}, Publisher: "Hachette"},
	{ISBN13: "9780441013593", ISBN10: "0441013597", Title: "Dune", Authors: []string{"Frank Herbert"}, Publisher: "Ace"},
	{ISBN13: "9780441104024", Title: "Children of Dune", Authors: []string{"Frank Herbert"}, Publisher: "Ace"},
	{ISBN13: "9780141036144", ISBN10: "0141036141", Title: "Nineteen Eighty-Four", Subtitle: "A Novel",
		Authors: []string{"George Orwell"}, Publisher: "Penguin UK"},
	{ISBN13: "9780451526342", Title: "Animal Farm", Authors: []string{"George Orwell"}, Publisher: "Signet"},
	{ISBN13: "9790000000011", Title: "<script>alert(1)</script>"},
	{ISBN13: "9790000000028", Title: `100% _wild_ "quotes" \back*`},
	{ISBN13: "9790000000035", Authors: []string{"Anonymous"}}, // no title
	{ISBN13: "9782070360192", Title: "L’Écume des jours", Authors: []string{"Boris Vian"}, Publisher: "Gallimard"},
	{ISBN13: "9780804429573", ISBN10: "080442957X", Title: "Steal This Book", Authors: []string{"Abbie Hoffman"}},
}

const (
	idefix   = "9782014002003"
	gaulois  = "9782012101333"
	dune     = "9780441013593"
	children = "9780441104024"
	orwell   = "9780141036144"
	script   = "9790000000011"
	wild     = "9790000000028"
	untitled = "9790000000035"
	ecume    = "9782070360192"
	steal    = "9780804429573" // ISBN-10 080442957X
)

// TestRunSC002 is spec 007 SC-002: every query finds exactly the expected books, in order.
func TestRunSC002(t *testing.T) {
	s, _ := openStore(t)
	fill(t, s, fixture)
	tests := []struct {
		q    string
		mode string
		want []string
	}{
		{"idefix", ModeText, []string{idefix}},
		{"IDÉFIX", ModeText, []string{idefix}},
		{"asterix uderzo", ModeText, []string{idefix, gaulois}},
		{"asterix herbert", ModeText, nil},
		{"gosc", ModeText, []string{idefix, gaulois}},
		{"d'asterix", ModeText, []string{idefix}},
		{"d’asterix", ModeText, []string{idefix}},
		{"albert rené", ModeText, []string{idefix, gaulois}},
		{"9782014002003", ModeISBN, []string{idefix}},
		{"2014002002", ModeISBN, []string{idefix}},
		{"978-2-01-400200-3", ModeISBN, []string{idefix}},
		{" 978 2 01 400200 3 ", ModeISBN, []string{idefix}},
		{"080442957X", ModeISBN, []string{steal}},
		{"080442957x", ModeISBN, []string{steal}},
		{"0-8044-2957-x", ModeISBN, []string{steal}},
		{"9782014002004", ModeText, nil}, // bad check digit: searched as text
		{"9780000000002", ModeISBN, nil}, // a valid ISBN the catalog doesn't hold
		{"2014002002 asterix", ModeText, []string{idefix}},
		{"978201", ModeText, []string{idefix, gaulois}},
		{"herbert", ModeText, []string{dune, children}},
		{"ace dune", ModeText, []string{dune, children}},
		{"orwell novel", ModeText, []string{orwell}},
		{"100%", ModeText, []string{wild}},
		{"_wild_", ModeText, []string{wild}},
		{`\back*`, ModeText, []string{wild}},
		{`"quotes"`, ModeText, []string{wild}},
		{"<script>", ModeText, []string{script}},
		{"anonymous", ModeText, []string{untitled}},
		{"écume", ModeText, []string{ecume}},
		{"zzzz", ModeText, nil},
		{"", ModeEmpty, nil},
		{"   ", ModeEmpty, nil},
	}
	for _, tt := range tests {
		t.Run(tt.q, func(t *testing.T) {
			res, err := Run(t.Context(), s, tt.q)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, b := range res.Books {
				got = append(got, b.ISBN13)
			}
			want := tt.want
			if want == nil {
				want = []string{}
			}
			if res.Mode != tt.mode || !slices.Equal(got, want) || res.Matches != len(want) || res.CatalogSize != len(fixture) {
				t.Errorf("Run(%q) = mode %s, %d matches %v of %d; want mode %s, %v of %d",
					tt.q, res.Mode, res.Matches, got, res.CatalogSize, tt.mode, want, len(fixture))
			}
		})
	}
}

func TestRunOver100(t *testing.T) {
	s, _ := openStore(t)
	ctx := t.Context()
	type entry struct {
		isbn string
		at   time.Time
	}
	var all []entry
	for i := range 150 {
		e := entry{isbn: fmt.Sprintf("97900000%05d", 149-i), at: t0.Add(time.Duration(i/2) * time.Minute)} // pairs tie
		all = append(all, e)
		if _, err := s.InsertOrIncrement(ctx, catalog.Book{ISBN13: e.isbn, Title: "Astérix"}, e.at); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.InsertOrIncrement(ctx, catalog.Book{ISBN13: "9780441013593", Title: "Dune"}, t0); err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(all, func(a, b entry) int {
		if c := b.at.Compare(a.at); c != 0 {
			return c
		}
		return strings.Compare(a.isbn, b.isbn)
	})

	res, err := Run(ctx, s, "asterix")
	if err != nil {
		t.Fatal(err)
	}
	if res.Matches != 150 || len(res.Books) != MaxBooks || res.CatalogSize != 151 {
		t.Fatalf("%d matches, %d books, size %d; want 150, 100, 151", res.Matches, len(res.Books), res.CatalogSize)
	}
	for i, b := range res.Books {
		if b.ISBN13 != all[i].isbn {
			t.Fatalf("book %d is %s, want %s", i, b.ISBN13, all[i].isbn)
		}
	}
}

func TestRunInvalid(t *testing.T) {
	c := &fakeCatalog{}
	for _, q := range []string{strings.Repeat("é", 201), "\xff", "ok\xc3"} {
		if _, err := Run(t.Context(), c, q); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("Run(%q): %v, want ErrInvalidQuery", q, err)
		}
	}
	if _, err := Run(t.Context(), c, strings.Repeat("é", 200)); err != nil {
		t.Errorf("200 characters: %v", err)
	}
}

// fakeCatalog fails the calls named in fail.
type fakeCatalog struct {
	fail string // "size", "get" or "each"
}

var errDisk = errors.New("disk I/O error")

func (f *fakeCatalog) err(name string) error {
	if f.fail == name {
		return errDisk
	}
	return nil
}

func (f *fakeCatalog) Size(context.Context) (int, error) { return 0, f.err("size") }
func (f *fakeCatalog) Get(context.Context, string) (catalog.Book, bool, error) {
	return catalog.Book{}, false, f.err("get")
}
func (f *fakeCatalog) Each(context.Context, func(catalog.Book) error) error { return f.err("each") }

func TestRunUnavailable(t *testing.T) {
	for _, tc := range []struct{ fail, q, mode string }{
		{"size", "", ModeEmpty},
		{"get", "9782014002003", ModeISBN},
		{"each", "dune", ModeText},
		{"size", "dune", ModeText},
	} {
		res, err := Run(t.Context(), &fakeCatalog{fail: tc.fail}, tc.q)
		if !errors.Is(err, ErrUnavailable) || !errors.Is(err, errDisk) || res.Mode != tc.mode {
			t.Errorf("%s failing on %q: mode %q, %v", tc.fail, tc.q, res.Mode, err)
		}
	}
}

// rowsHash hashes every stored column of every book, read through a separate connection.
func rowsHash(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(t.Context(), `SELECT * FROM books ORDER BY isbn13`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n := 0
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		_, _ = fmt.Fprintf(h, "%q\n", vals)
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no rows to hash")
	}
	return fmt.Sprintf("%x/%d", h.Sum(nil), n)
}

// TestSearchChangesNothing is spec 007 SC-003: after many searches of every kind, every stored
// record is byte for byte what it was.
func TestSearchChangesNothing(t *testing.T) {
	s, path := openStore(t)
	books := slices.Clone(fixture)
	for i := len(books); i < 50; i++ {
		books = append(books, catalog.Book{ISBN13: "97910000" + fmt.Sprintf("%05d", i), Title: "Book " + strconv.Itoa(i),
			Authors: []string{"Author"}, CoverURL: "https://example.org/c.jpg"})
	}
	fill(t, s, books)
	before := rowsHash(t, path)

	mux := http.NewServeMux()
	Register(mux, s, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	queries := []string{"", "  ", "idefix", "asterix uderzo", "9782014002003", "2014002002", "978-2-01-400200-3",
		"9780000000002", "book 1", "zzzz", strings.Repeat("a", 201), "\xff"}
	for i := range 200 {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/search?q="+url.QueryEscape(queries[i%len(queries)]), nil))
		if w.Code != http.StatusOK && w.Code != http.StatusBadRequest {
			t.Fatalf("search %d: status %d", i, w.Code)
		}
	}
	if after := rowsHash(t, path); after != before {
		t.Errorf("records changed:\nbefore %s\nafter  %s", before, after)
	}
}
