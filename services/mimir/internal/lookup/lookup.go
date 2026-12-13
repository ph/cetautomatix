// Package lookup answers book lookups: from the catalog when it knows the book, otherwise from
// Google Books or, when Google Books has no entry, from Open Library, storing what it fetched.
// See specs 001 and 005.
package lookup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
	"github.com/ph/cetautomatix/services/mimir/internal/openlibrary"
)

var (
	// ErrInvalid means the code is not a valid barcode or ISBN.
	ErrInvalid = barcode.ErrInvalid
	// ErrNotSupported means the code is a valid barcode that isn't a book.
	ErrNotSupported = errors.New("not a book")
	// ErrUnavailable means the catalog could not be used; retrying later may work.
	ErrUnavailable = errors.New("catalog unavailable")
)

// Catalog stores books and counts lookups.
type Catalog interface {
	Increment(ctx context.Context, isbn13 string, now time.Time) (catalog.Book, bool, error)
	InsertOrIncrement(ctx context.Context, b catalog.Book, now time.Time) (catalog.Book, error)
}

// Fetcher gets a book's details from an outside source. The main fetcher returns the googlebooks
// package's errors, the fallback the openlibrary package's.
type Fetcher interface {
	Lookup(ctx context.Context, code barcode.Code) (catalog.Book, error)
}

// Source says where an answer came from.
type Source string

// The sources of an answer.
const (
	SourceCatalog     Source = "catalog"
	SourceGoogleBooks Source = "google_books"
	SourceOpenLibrary Source = "open_library"
)

// Fallback outcomes, logged as open_library (spec 005 FR-012).
const (
	FallbackFound       = "found"
	FallbackNotFound    = "not_found"
	FallbackUnavailable = "unavailable"
)

// lookupDeadline bounds a whole lookup, so every answer comes within 8 s (spec 005 FR-010).
var lookupDeadline = 7500 * time.Millisecond

// Result is the outcome of a lookup. On success it holds the book. On failure,
// ISBN13 is set once the code parsed as a book, and Source names the step that
// failed, so the failure can be logged and traced.
type Result struct {
	Book   catalog.Book
	Source Source
	ISBN13 string
	// Fallback is "" when Open Library wasn't tried, otherwise its outcome.
	Fallback string
}

// Service runs lookups.
type Service struct {
	Catalog Catalog
	Fetcher Fetcher
	// Fallback is consulted only when Fetcher reports googlebooks.ErrNotFound; may be nil.
	Fallback Fetcher
	Now      func() time.Time // defaults to time.Now
}

// Lookup parses raw and returns the book, counting the lookup.
func (s *Service) Lookup(ctx context.Context, raw string) (Result, error) {
	code, err := barcode.Parse(raw)
	if err != nil {
		return Result{}, err
	}
	if code.Kind != barcode.Book {
		return Result{}, ErrNotSupported
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	ctx, cancel := context.WithTimeout(ctx, lookupDeadline)
	defer cancel()

	b, ok, err := s.Catalog.Increment(ctx, code.ISBN13, now())
	if err != nil {
		return Result{ISBN13: code.ISBN13, Source: SourceCatalog}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if ok {
		return Result{Book: b, Source: SourceCatalog, ISBN13: code.ISBN13}, nil
	}

	source, fallback := SourceGoogleBooks, ""
	fetched, err := s.Fetcher.Lookup(ctx, code)
	if errors.Is(err, googlebooks.ErrNotFound) && s.Fallback != nil {
		source = SourceOpenLibrary
		fetched, err = s.Fallback.Lookup(ctx, code)
		switch {
		case err == nil:
			fallback = FallbackFound
		case errors.Is(err, openlibrary.ErrNotFound):
			fallback = FallbackNotFound
		default:
			fallback = FallbackUnavailable
			if !errors.Is(err, openlibrary.ErrUnavailable) {
				err = fmt.Errorf("%w: %v", openlibrary.ErrUnavailable, err)
			}
		}
	}
	if err != nil {
		return Result{ISBN13: code.ISBN13, Source: source, Fallback: fallback}, err
	}
	fetched.ISBN13, fetched.ISBN10 = code.ISBN13, code.ISBN10
	b, err = s.Catalog.InsertOrIncrement(ctx, fetched, now())
	if err != nil {
		return Result{ISBN13: code.ISBN13, Source: SourceCatalog, Fallback: fallback}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return Result{Book: b, Source: source, ISBN13: code.ISBN13, Fallback: fallback}, nil
}
