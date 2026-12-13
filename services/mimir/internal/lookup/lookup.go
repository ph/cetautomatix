// Package lookup answers book lookups: from the catalog when it knows the book,
// otherwise from Google Books, storing what it fetched. See data-model.md.
package lookup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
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

// Fetcher gets a book's details from the outside source. It returns the
// googlebooks package's errors.
type Fetcher interface {
	Lookup(ctx context.Context, code barcode.Code) (catalog.Book, error)
}

// Source says where an answer came from.
type Source string

// The sources of an answer.
const (
	SourceCatalog     Source = "catalog"
	SourceGoogleBooks Source = "google_books"
)

// Result is the outcome of a lookup. On success it holds the book. On failure,
// ISBN13 is set once the code parsed as a book, and Source names the step that
// failed, so the failure can be logged and traced.
type Result struct {
	Book   catalog.Book
	Source Source
	ISBN13 string
}

// Service runs lookups.
type Service struct {
	Catalog Catalog
	Fetcher Fetcher
	Now     func() time.Time // defaults to time.Now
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

	b, ok, err := s.Catalog.Increment(ctx, code.ISBN13, now())
	if err != nil {
		return Result{ISBN13: code.ISBN13, Source: SourceCatalog}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if ok {
		return Result{Book: b, Source: SourceCatalog, ISBN13: code.ISBN13}, nil
	}

	fetched, err := s.Fetcher.Lookup(ctx, code)
	if err != nil {
		return Result{ISBN13: code.ISBN13, Source: SourceGoogleBooks}, err
	}
	fetched.ISBN13, fetched.ISBN10 = code.ISBN13, code.ISBN10
	b, err = s.Catalog.InsertOrIncrement(ctx, fetched, now())
	if err != nil {
		return Result{ISBN13: code.ISBN13, Source: SourceCatalog}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return Result{Book: b, Source: SourceGoogleBooks, ISBN13: code.ISBN13}, nil
}
