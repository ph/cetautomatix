// Package catalog stores the books mimir has looked up, in a local SQLite file.
package catalog

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver; pure Go, no cgo
)

//go:embed schema.sql
var schema string

// Book is one catalog entry.
type Book struct {
	ISBN13        string
	ISBN10        string
	Title         string
	Subtitle      string
	Authors       []string
	Publisher     string
	PublishedDate string // as given by the source: YYYY, YYYY-MM or YYYY-MM-DD
	PageCount     int    // 0 when unknown
	Language      string
	CoverURL      string // https, or empty when there is no cover
	LookupCount   int
	FirstSeen     time.Time
	LastLookedUp  time.Time
}

// Store is the catalog.
type Store struct {
	db *sql.DB
}

const columns = `isbn13, isbn10, title, subtitle, authors, publisher, published_date,
	page_count, language, cover_url, lookup_count, first_seen, last_looked_up`

// Open opens or creates the catalog at path and applies the schema.
func Open(ctx context.Context, path string) (*Store, error) {
	// The path goes into a "file:" connection string, where ? and # have meaning.
	if path == "" || strings.ContainsAny(path, "?#") {
		return nil, fmt.Errorf("open catalog: invalid path %q: must be non-empty without ? or #", path)
	}
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "busy_timeout(5000)")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("open catalog: %w", err)
	}
	// One connection: SQLite has a single writer anyway, and serializing in Go
	// avoids "database is locked" errors when lookups race (research R4).
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return nil, errors.Join(fmt.Errorf("apply catalog schema: %w", err), db.Close())
	}
	return &Store{db: db}, nil
}

// Close closes the catalog.
func (s *Store) Close() error {
	return s.db.Close()
}

// Increment adds one to the count of the book with isbn13 and returns it. It
// reports false, and changes nothing, when the catalog does not hold the book.
func (s *Store) Increment(ctx context.Context, isbn13 string, now time.Time) (Book, bool, error) {
	row := s.db.QueryRowContext(ctx, `UPDATE books
		SET lookup_count = lookup_count + 1, last_looked_up = ?
		WHERE isbn13 = ?
		RETURNING `+columns, formatTime(now), isbn13)
	b, err := scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Book{}, false, nil
	}
	if err != nil {
		return Book{}, false, fmt.Errorf("increment %s: %w", isbn13, err)
	}
	return b, true, nil
}

// InsertOrIncrement stores b with a count of 1. If another lookup stored the
// same book first, it adds one to that book's count instead and keeps its
// details. Either way it returns the stored book.
func (s *Store) InsertOrIncrement(ctx context.Context, b Book, now time.Time) (Book, error) {
	authors := b.Authors
	if authors == nil {
		authors = []string{}
	}
	aj, err := json.Marshal(authors)
	if err != nil {
		return Book{}, fmt.Errorf("encode authors: %w", err)
	}
	ts := formatTime(now)
	row := s.db.QueryRowContext(ctx, `INSERT INTO books (`+columns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
		ON CONFLICT (isbn13) DO UPDATE
		SET lookup_count = lookup_count + 1, last_looked_up = excluded.last_looked_up
		RETURNING `+columns,
		b.ISBN13, b.ISBN10, b.Title, b.Subtitle, string(aj), b.Publisher, b.PublishedDate,
		b.PageCount, b.Language, b.CoverURL, ts, ts)
	out, err := scan(row)
	if err != nil {
		return Book{}, fmt.Errorf("insert %s: %w", b.ISBN13, err)
	}
	return out, nil
}

// OpenReadOnly opens a second, read-only handle on a catalog that Open has already created,
// for searching (spec 007). SQLite refuses every write through it, and in WAL mode its reads
// never wait for, nor hold up, the lookups that go through Open's single connection
// (spec 007 FR-007, FR-014).
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	if path == "" || strings.ContainsAny(path, "?#") {
		return nil, fmt.Errorf("open catalog: invalid path %q: must be non-empty without ? or #", path)
	}
	q := url.Values{}
	q.Add("_pragma", "query_only(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("open catalog read-only: %w", err)
	}
	db.SetMaxOpenConns(2) // two searches at once at most
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("open catalog read-only: %w", err), db.Close())
	}
	return &Store{db: db}, nil
}

// Size returns the number of books in the catalog. It only reads (spec 007 FR-007).
func (s *Store) Size(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM books`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count books: %w", err)
	}
	return n, nil
}

// Get returns the book with this ISBN-13, and false when the catalog doesn't hold it. Unlike
// Increment it changes nothing.
func (s *Store) Get(ctx context.Context, isbn13 string) (Book, bool, error) {
	b, err := scan(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM books WHERE isbn13 = ?`, isbn13))
	if errors.Is(err, sql.ErrNoRows) {
		return Book{}, false, nil
	}
	if err != nil {
		return Book{}, false, fmt.Errorf("get %s: %w", isbn13, err)
	}
	return b, true, nil
}

// Each calls fn for every book, most recently looked up first and then by ISBN-13, and stops
// at the first error fn returns. It only reads. fn must not call the Store: the catalog has
// connection Each holds until it returns (Open has only one).
func (s *Store) Each(ctx context.Context, fn func(Book) error) error {
	// julianday, not the text: RFC 3339 with a varying number of fractional digits doesn't
	// sort as text ("05.5Z" < "05Z").
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM books
		ORDER BY julianday(last_looked_up) DESC, isbn13 ASC`)
	if err != nil {
		return fmt.Errorf("list books: %w", err)
	}
	defer func() { _ = rows.Close() }() // read-only; Err below reports what matters
	for rows.Next() {
		b, err := scan(rows)
		if err != nil {
			return fmt.Errorf("list books: %w", err)
		}
		if err := fn(b); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list books: %w", err)
	}
	return nil
}

// scanner is what *sql.Row and *sql.Rows have in common.
type scanner interface {
	Scan(dest ...any) error
}

func scan(row scanner) (Book, error) {
	var (
		b                    Book
		authors, first, last string
	)
	if err := row.Scan(&b.ISBN13, &b.ISBN10, &b.Title, &b.Subtitle, &authors, &b.Publisher,
		&b.PublishedDate, &b.PageCount, &b.Language, &b.CoverURL, &b.LookupCount, &first, &last); err != nil {
		return Book{}, err
	}
	if err := json.Unmarshal([]byte(authors), &b.Authors); err != nil {
		return Book{}, fmt.Errorf("decode authors: %w", err)
	}
	if b.Authors == nil {
		b.Authors = []string{}
	}
	var err error
	if b.FirstSeen, err = time.Parse(time.RFC3339Nano, first); err != nil {
		return Book{}, fmt.Errorf("decode first_seen: %w", err)
	}
	if b.LastLookedUp, err = time.Parse(time.RFC3339Nano, last); err != nil {
		return Book{}, fmt.Errorf("decode last_looked_up: %w", err)
	}
	return b, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}
