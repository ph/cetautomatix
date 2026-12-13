// Package scan sends one code to mimir through its generated client and turns every possible
// answer into a Result with a plain-language reason (spec 003, research R3 and R7).
package scan

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ph/cetautomatix/services/mimir/client"
)

// MaxLen is the longest code sent to mimir, in bytes after trimming. mimir answers
// invalid_code beyond it, so longer input is reported without being sent.
const MaxLen = 32

// LookupTimeout is how long one lookup may take before it is reported as "did not answer".
const LookupTimeout = 10 * time.Second

// lookupTimeout is LookupTimeout, shortened by tests.
var lookupTimeout = LookupTimeout

// Reason says why a lookup did not give a book.
type Reason string

// The reasons a lookup can fail.
const (
	Invalid      Reason = "invalid"
	NotBook      Reason = "not_book"
	NotFound     Reason = "not_found"
	Unavailable  Reason = "unavailable"
	ServiceError Reason = "service_error"
	Unreachable  Reason = "unreachable"
	Timeout      Reason = "timeout"
	Cancelled    Reason = "cancelled"
	Unexpected   Reason = "unexpected"
)

// Failure is a lookup that did not give a book. Status is the HTTP status when mimir answered.
type Failure struct {
	Reason Reason
	Status int
}

// Result is the outcome of one code: exactly one of Book and Failure is set.
type Result struct {
	Code    string
	Book    *client.Book
	Failure *Failure
}

// Found reports whether the code resolved to a book.
func (r Result) Found() bool { return r.Book != nil }

// Normalize trims the spaces around a scanned or typed line.
func Normalize(line string) string { return strings.TrimSpace(line) }

// NewClient returns a client for mimir on 127.0.0.1 at port. The host is fixed (FR-010).
func NewClient(port int) (*client.ClientWithResponses, error) {
	return client.NewClientWithResponses(
		fmt.Sprintf("http://127.0.0.1:%d", port),
		client.WithHTTPClient(&http.Client{}), // the per-lookup context sets the time limit
	)
}

// Lookup sends code to mimir and maps the answer, or the lack of one, to a Result. It never
// takes longer than LookupTimeout, and returns Cancelled once ctx is cancelled.
func Lookup(ctx context.Context, c client.ClientWithResponsesInterface, code string) Result {
	r := Result{Code: code}
	fail := func(reason Reason, status int) Result {
		r.Failure = &Failure{Reason: reason, Status: status}
		return r
	}
	if len(code) > MaxLen {
		return fail(Invalid, 0)
	}

	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	resp, err := c.LookupBookWithResponse(ctx, code)
	if err != nil {
		return fail(classify(ctx, err), 0)
	}

	switch {
	case resp.JSON200 != nil:
		r.Book = resp.JSON200
		return r
	case resp.JSON400 != nil:
		return fail(Invalid, resp.StatusCode())
	case resp.JSON422 != nil:
		return fail(NotBook, resp.StatusCode())
	case resp.JSON404 != nil:
		return fail(NotFound, resp.StatusCode())
	case resp.JSON503 != nil:
		return fail(Unavailable, resp.StatusCode())
	case resp.JSON500 != nil:
		return fail(ServiceError, resp.StatusCode())
	default:
		return fail(Unexpected, resp.StatusCode())
	}
}

// classify maps a transport or decoding error to a reason. The context is checked first: once
// it is done, any error that follows is a consequence of it.
func classify(ctx context.Context, err error) Reason {
	switch {
	case errors.Is(ctx.Err(), context.Canceled), errors.Is(err, context.Canceled):
		return Cancelled
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		return Timeout
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return Unreachable
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return Timeout
	}
	return Unexpected
}

// Message is the plain-language text for a failure (FR-007). It never contains raw error text.
func (f Failure) Message(port int) string {
	switch f.Reason {
	case Invalid:
		return "not a valid barcode"
	case NotBook:
		return "not a book"
	case NotFound:
		return "book not found"
	case Unavailable:
		return "book source temporarily unavailable, try again later"
	case ServiceError:
		return "lookup service error, check mimir's log or its Google Books key"
	case Unreachable:
		return fmt.Sprintf("mimir is not reachable on 127.0.0.1:%d", port)
	case Timeout:
		return "mimir did not answer within 10 s"
	case Cancelled:
		return "cancelled"
	default:
		if f.Status != 0 {
			return fmt.Sprintf("unexpected answer from mimir (HTTP %d)", f.Status)
		}
		return "unexpected answer from mimir"
	}
}

// Symbols that start every row, so a row reads without colour (FR-014).
const (
	SymbolBook    = "✓"
	SymbolFailure = "✗"
)

// Row is the one-line text for a result. With width > 0 the row fits in width runes: the
// title and authors are cut with "…" first. width 0 means no limit (plain output).
func Row(r Result, port, width int) string {
	if r.Failure != nil {
		return Fit(fmt.Sprintf("%s %s  %s", SymbolFailure, r.Code, r.Failure.Message(port)), width)
	}
	b := r.Book
	what := b.Title
	if what == "" {
		what = "(untitled)"
	}
	if len(b.Authors) > 0 {
		what += " — " + strings.Join(b.Authors, ", ")
	}
	where := "in catalog"
	if b.Source != client.Catalog { // just fetched from a book source (Google Books or Open Library)
		where = "new"
	}
	head := fmt.Sprintf("%s %s  ", SymbolBook, r.Code)
	tail := fmt.Sprintf("  ·  #%d  ·  %s", b.LookupCount, where)
	if width > 0 {
		avail := width - utf8.RuneCountInString(head) - utf8.RuneCountInString(tail)
		if avail < 2 {
			return Fit(head+what+tail, width)
		}
		what = Fit(what, avail)
	}
	return head + what + tail
}

// Summary is the closing count line, the same in every mode.
func Summary(scanned, found, failed int) string {
	return fmt.Sprintf("scanned %d · found %d · failed %d", scanned, found, failed)
}

// Fit cuts s to width runes, ending in "…" when cut. width <= 0 means no limit.
func Fit(s string, width int) string {
	if width <= 0 || utf8.RuneCountInString(s) <= width {
		return s
	}
	runes := []rune(s)
	return string(runes[:width-1]) + "…"
}
