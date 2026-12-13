// Package googlebooks fetches a book's details from the Google Books API.
package googlebooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

const (
	// DefaultBaseURL is the Google Books API.
	DefaultBaseURL = "https://www.googleapis.com"
	// DefaultTimeout keeps first-time lookups within the 3-second target (spec SC-002).
	DefaultTimeout = 2500 * time.Millisecond
	// maxBody caps how much of a response is read.
	maxBody = 4 << 20
)

var (
	// ErrNotFound means Google Books has no entry listing the ISBN.
	ErrNotFound = errors.New("google books: no book with this ISBN")
	// ErrUnavailable means Google Books could not answer now; retrying later may work.
	ErrUnavailable = errors.New("google books: unavailable")
	// ErrRejected means Google Books refused the request itself, usually because of the API key.
	ErrRejected = errors.New("google books: request rejected")
)

// Client calls Google Books.
type Client struct {
	BaseURL string        // defaults to DefaultBaseURL
	APIKey  string        // sent in the X-Goog-Api-Key header, never in the URL
	HTTP    *http.Client  // defaults to http.DefaultClient
	Timeout time.Duration // defaults to DefaultTimeout
}

type response struct {
	Items []struct {
		VolumeInfo volumeInfo `json:"volumeInfo"`
	} `json:"items"`
}

type volumeInfo struct {
	Title               string   `json:"title"`
	Subtitle            string   `json:"subtitle"`
	Authors             []string `json:"authors"`
	Publisher           string   `json:"publisher"`
	PublishedDate       string   `json:"publishedDate"`
	PageCount           int      `json:"pageCount"`
	Language            string   `json:"language"`
	IndustryIdentifiers []struct {
		Type       string `json:"type"`
		Identifier string `json:"identifier"`
	} `json:"industryIdentifiers"`
	ImageLinks struct {
		SmallThumbnail string `json:"smallThumbnail"`
		Thumbnail      string `json:"thumbnail"`
	} `json:"imageLinks"`
}

// Lookup returns the details of the book with code's ISBN. The returned book
// carries code's ISBNs and no count or dates.
func (c *Client) Lookup(ctx context.Context, code barcode.Code) (catalog.Book, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	u := base + "/books/v1/volumes?" + url.Values{"q": {"isbn:" + code.ISBN13}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return catalog.Book{}, fmt.Errorf("%w: build request: %v", ErrRejected, err)
	}
	req.Header.Set("X-Goog-Api-Key", c.APIKey)
	req.Header.Set("Accept", "application/json")

	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		// The URL in err holds no secret: the key travels in a header.
		return catalog.Book{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden:
		// Google also refuses over-quota calls with 403; those are temporary.
		if reason := quotaReason(resp.Body); reason != "" {
			return catalog.Book{}, fmt.Errorf("%w: HTTP 403 %s", ErrUnavailable, reason)
		}
		return catalog.Book{}, fmt.Errorf("%w: HTTP 403", ErrRejected)
	case http.StatusBadRequest, http.StatusUnauthorized:
		return catalog.Book{}, fmt.Errorf("%w: HTTP %d", ErrRejected, resp.StatusCode)
	default:
		return catalog.Book{}, fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}

	var r response
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&r); err != nil {
		return catalog.Book{}, fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}
	for _, it := range r.Items {
		v := it.VolumeInfo
		if lists(v, code) {
			return catalog.Book{
				ISBN13:        code.ISBN13,
				ISBN10:        code.ISBN10,
				Title:         v.Title,
				Subtitle:      v.Subtitle,
				Authors:       v.Authors,
				Publisher:     v.Publisher,
				PublishedDate: v.PublishedDate,
				PageCount:     v.PageCount,
				Language:      v.Language,
				CoverURL:      cover(v),
			}, nil
		}
	}
	return catalog.Book{}, ErrNotFound
}

// quotaReasons are the Google API error reasons that mean a usage limit was hit.
var quotaReasons = map[string]bool{
	"dailyLimitExceeded":    true,
	"rateLimitExceeded":     true,
	"quotaExceeded":         true,
	"userRateLimitExceeded": true,
}

// quotaReason returns the error reason when a Google API error body says a
// usage limit was hit, or "" otherwise.
func quotaReason(body io.Reader) string {
	var e struct {
		Error struct {
			Status string `json:"status"`
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&e) != nil {
		return ""
	}
	for _, x := range e.Error.Errors {
		if quotaReasons[x.Reason] {
			return x.Reason
		}
	}
	if e.Error.Status == "RESOURCE_EXHAUSTED" {
		return e.Error.Status
	}
	return ""
}

// lists reports whether the volume's identifiers include code's ISBN-13 or ISBN-10.
func lists(v volumeInfo, code barcode.Code) bool {
	for _, id := range v.IndustryIdentifiers {
		switch {
		case id.Type == "ISBN_13" && id.Identifier == code.ISBN13:
			return true
		case id.Type == "ISBN_10" && code.ISBN10 != "" && strings.EqualFold(id.Identifier, code.ISBN10):
			return true
		}
	}
	return false
}

// cover returns the thumbnail link, falling back to the small one, as https.
func cover(v volumeInfo) string {
	link := v.ImageLinks.Thumbnail
	if link == "" {
		link = v.ImageLinks.SmallThumbnail
	}
	switch {
	case strings.HasPrefix(link, "https://"):
		return link
	case strings.HasPrefix(link, "http://"):
		return "https://" + strings.TrimPrefix(link, "http://")
	}
	return ""
}
