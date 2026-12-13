// Package search answers GET /search: it finds books in the catalog by words or by ISBN,
// without changing anything (spec 007).
package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

const (
	MaxQuery = 200 // characters in a query
	MaxBooks = 100 // books in one answer
)

// Modes, as logged.
const (
	ModeEmpty = "empty"
	ModeText  = "text"
	ModeISBN  = "isbn"
)

var (
	ErrInvalidQuery = errors.New("invalid query")
	ErrUnavailable  = errors.New("catalog unavailable")
)

// Catalog is the read-only part of the catalog that search uses (spec 007 FR-007): it holds no
// method that writes.
type Catalog interface {
	Size(ctx context.Context) (int, error)
	Get(ctx context.Context, isbn13 string) (catalog.Book, bool, error)
	Each(ctx context.Context, fn func(catalog.Book) error) error
}

// Result is one answer.
type Result struct {
	Mode        string
	CatalogSize int
	Matches     int
	Books       []catalog.Book // at most MaxBooks, most recently looked up first
}

// Run finds the books matching q.
func Run(ctx context.Context, c Catalog, q string) (Result, error) {
	if !utf8.ValidString(q) || utf8.RuneCountInString(q) > MaxQuery {
		return Result{}, ErrInvalidQuery
	}
	res := Result{Books: []catalog.Book{}}
	code, err := barcode.Parse(strings.TrimSpace(q)) // spaces and hyphens inside are ignored
	isbn := err == nil && code.Kind == barcode.Book
	switch {
	case strings.TrimSpace(q) == "":
		res.Mode = ModeEmpty
	case isbn:
		res.Mode = ModeISBN
		b, ok, err := c.Get(ctx, code.ISBN13)
		if err != nil {
			return Result{Mode: res.Mode}, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		if ok {
			res.Matches, res.Books = 1, append(res.Books, b)
		}
	default:
		res.Mode = ModeText
		words := strings.Fields(normalise(q))
		err := c.Each(ctx, func(b catalog.Book) error {
			text := recordText(b)
			for _, w := range words {
				if !strings.Contains(text, w) {
					return nil
				}
			}
			res.Matches++
			if len(res.Books) < MaxBooks {
				res.Books = append(res.Books, b)
			}
			return nil
		})
		if err != nil {
			return Result{Mode: res.Mode}, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
	}
	n, err := c.Size(ctx)
	if err != nil {
		return Result{Mode: res.Mode}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	res.CatalogSize = n
	return res, nil
}
