package openlibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

const (
	// DefaultBaseURL is Open Library.
	DefaultBaseURL = "https://openlibrary.org"
	// DefaultTimeout bounds the edition request, including the wait for its turn (research R6).
	DefaultTimeout = 3500 * time.Millisecond
	// DefaultBudget bounds the whole Open Library step; the authors request gets what's left.
	DefaultBudget = 4500 * time.Millisecond

	maxBody    = 1 << 20
	maxAuthors = 10
	maxContact = 254

	userAgent = "mimir (cetautomatix)"
)

var (
	// ErrNotFound means Open Library has no usable edition listing the ISBN.
	ErrNotFound = errors.New("open library: no edition for this ISBN")
	// ErrUnavailable means Open Library could not answer usefully now; retrying later may work.
	ErrUnavailable = errors.New("open library: unavailable")

	editionKey = regexp.MustCompile(`^/books/(OL[0-9]+M)$`)
)

// Client calls Open Library's Books API. The zero value is ready to use; it must not be copied
// after first use.
type Client struct {
	BaseURL string        // defaults to DefaultBaseURL
	HTTP    *http.Client  // defaults to a client with no cookie jar
	Timeout time.Duration // defaults to DefaultTimeout
	Budget  time.Duration // defaults to DefaultBudget
	// Contact, when set, is added to the User-Agent, which lets Open Library allow 3 requests
	// a second instead of 1 (spec 005 FR-013). Check it with ValidateContact. Never logged.
	Contact string

	interval time.Duration // tests override the gate interval

	once   sync.Once
	gate   *gate
	flight *flight
}

// ValidateContact trims s and checks it can go in the User-Agent: "" (no contact) or 1–254
// characters with no control characters and none of ( ) ;. The error never holds s.
func ValidateContact(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if utf8.RuneCountInString(s) > maxContact || !utf8.ValidString(s) {
		return "", errors.New("contact must be at most 254 characters of valid text")
	}
	for _, r := range s {
		if unicode.IsControl(r) || strings.ContainsRune("();", r) {
			return "", errors.New("contact must not contain control characters or ( ) ;")
		}
	}
	return s, nil
}

func (c *Client) init() {
	c.once.Do(func() {
		iv := time.Second
		if c.Contact != "" {
			iv = 334 * time.Millisecond
		}
		if c.interval > 0 {
			iv = c.interval
		}
		c.gate = &gate{interval: iv}
		c.flight = &flight{}
	})
}

// Lookup returns the details of the edition listing code's ISBN. Simultaneous lookups of the
// same ISBN share one fetch. The book carries code's ISBNs and no count or dates.
func (c *Client) Lookup(ctx context.Context, code barcode.Code) (catalog.Book, error) {
	c.init()
	base := context.WithoutCancel(ctx) // one caller giving up must not cancel the others
	return c.flight.do(ctx, code.ISBN13, func() (catalog.Book, error) { return c.fetch(base, code) })
}

// edition is the part of a jscmd=details record mimir uses.
type edition struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Authors  []struct {
		Name string `json:"name"`
	} `json:"authors"`
	Publishers    []string `json:"publishers"`
	PublishDate   string   `json:"publish_date"`
	NumberOfPages int      `json:"number_of_pages"`
	Languages     []struct {
		Key string `json:"key"`
	} `json:"languages"`
	Covers   []int    `json:"covers"`
	ISBN13   []string `json:"isbn_13"`
	ISBN10   []string `json:"isbn_10"`
	Location string   `json:"location"`
	Type     struct {
		Key string `json:"key"`
	} `json:"type"`
}

type detailsAnswer struct {
	Details edition `json:"details"`
}

type dataAnswer struct {
	Authors []struct {
		Name string `json:"name"`
	} `json:"authors"`
}

func (c *Client) fetch(base context.Context, code barcode.Code) (catalog.Book, error) {
	budget := c.Budget
	if budget <= 0 {
		budget = DefaultBudget
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(base, budget)
	defer cancel()

	key := "ISBN:" + code.ISBN13
	ed, err := c.details(ctx, timeout, key)
	if err != nil {
		return catalog.Book{}, err
	}
	if ed.Type.Key == "/type/redirect" { // follow a moved edition once (research R3)
		m := editionKey.FindStringSubmatch(ed.Location)
		if m == nil {
			return catalog.Book{}, ErrNotFound
		}
		key = "OLID:" + m[1]
		if ed, err = c.details(ctx, timeout, key); err != nil {
			return catalog.Book{}, err
		}
	}
	switch {
	case ed.Type.Key == "/type/redirect", ed.Type.Key == "/type/delete":
		return catalog.Book{}, ErrNotFound
	case !listsISBN(ed, code):
		return catalog.Book{}, ErrNotFound
	case strings.TrimSpace(ed.Title) == "":
		return catalog.Book{}, fmt.Errorf("%w: edition has no title", ErrUnavailable)
	}

	b := catalog.Book{
		ISBN13:        code.ISBN13,
		ISBN10:        code.ISBN10,
		Title:         ed.Title,
		Subtitle:      ed.Subtitle,
		PublishedDate: ed.PublishDate,
		PageCount:     max(ed.NumberOfPages, 0),
	}
	if len(ed.Publishers) > 0 {
		b.Publisher = ed.Publishers[0]
	}
	if len(ed.Languages) > 0 {
		b.Language = languageCode(ed.Languages[0].Key)
	}
	if len(ed.Covers) > 0 && ed.Covers[0] > 0 {
		b.CoverURL = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-M.jpg", ed.Covers[0])
	}
	names := make([]string, 0, len(ed.Authors))
	for _, a := range ed.Authors {
		names = append(names, a.Name)
	}
	b.Authors = authors(names)
	if len(b.Authors) == 0 {
		// The work's authors, from one more request; failing it leaves no authors (spec 005).
		var d map[string]dataAnswer
		if err := c.get(ctx, key, "data", &d); err == nil {
			names = names[:0]
			for _, a := range d[key].Authors {
				names = append(names, a.Name)
			}
			b.Authors = authors(names)
		}
	}
	return b, nil
}

// details fetches the edition record for bibkey within timeout.
func (c *Client) details(ctx context.Context, timeout time.Duration, bibkey string) (edition, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var ans map[string]detailsAnswer
	if err := c.get(ctx, bibkey, "details", &ans); err != nil {
		return edition{}, err
	}
	a, ok := ans[bibkey]
	if !ok {
		return edition{}, ErrNotFound
	}
	return a.Details, nil
}

// get waits for its turn, sends one Books API request and decodes the answer into out. An empty
// answer ({}) is ErrNotFound.
func (c *Client) get(ctx context.Context, bibkey, jscmd string, out any) error {
	if err := c.gate.wait(ctx); err != nil {
		return err
	}
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	q := url.Values{"bibkeys": {bibkey}, "format": {"json"}, "jscmd": {jscmd}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/books?"+q.Encode(), nil)
	if err != nil {
		return fmt.Errorf("%w: build request: %v", ErrUnavailable, err)
	}
	ua := userAgent
	if c.Contact != "" {
		ua = "mimir (cetautomatix; " + c.Contact + ")"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json")

	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return fmt.Errorf("%w: read answer: %v", ErrUnavailable, err)
	}
	if len(body) > maxBody {
		return fmt.Errorf("%w: answer over %d bytes", ErrUnavailable, maxBody)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("%w: decode answer: %v", ErrUnavailable, err)
	}
	if len(raw) == 0 {
		return ErrNotFound
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%w: decode answer: %v", ErrUnavailable, err)
	}
	return nil
}

// listsISBN reports whether the edition lists code's ISBN-13 or ISBN-10, or lists no ISBN at all.
func listsISBN(ed edition, code barcode.Code) bool {
	if len(ed.ISBN13) == 0 && len(ed.ISBN10) == 0 {
		return true
	}
	for _, s := range ed.ISBN13 {
		if s == code.ISBN13 {
			return true
		}
	}
	for _, s := range ed.ISBN10 {
		if code.ISBN10 != "" && strings.EqualFold(s, code.ISBN10) {
			return true
		}
	}
	return false
}

// authors keeps the order, drops blank and repeated names, and keeps at most maxAuthors.
func authors(names []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
		if len(out) == maxAuthors {
			break
		}
	}
	return out
}
