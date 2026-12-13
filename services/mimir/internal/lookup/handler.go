package lookup

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
	"github.com/ph/cetautomatix/services/mimir/internal/openlibrary"
)

// Register adds GET /lookup/{code} to mux (contracts/http-lookup.md).
func Register(mux *http.ServeMux, s *Service, logger *slog.Logger) {
	mux.Handle("GET /lookup/{code}", &handler{service: s, logger: logger})
}

type handler struct {
	service *Service
	logger  *slog.Logger
}

type bookJSON struct {
	ISBN13        string   `json:"isbn13"`
	ISBN10        string   `json:"isbn10"`
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle"`
	Authors       []string `json:"authors"`
	Publisher     string   `json:"publisher"`
	PublishedDate string   `json:"published_date"`
	PageCount     int      `json:"page_count"`
	Language      string   `json:"language"`
	CoverURL      string   `json:"cover_url"`
	LookupCount   int      `json:"lookup_count"`
	FirstSeen     string   `json:"first_seen"`
	Source        Source   `json:"source"`
}

// outcome maps a lookup error to its log outcome, HTTP status and error code.
func outcome(err error) (name string, status int, code string) {
	switch {
	case errors.Is(err, ErrInvalid):
		return "invalid", http.StatusBadRequest, "invalid_code"
	case errors.Is(err, ErrNotSupported):
		return "not_supported", http.StatusUnprocessableEntity, "not_supported"
	case errors.Is(err, googlebooks.ErrNotFound), errors.Is(err, openlibrary.ErrNotFound):
		return "not_found", http.StatusNotFound, "not_found"
	case errors.Is(err, googlebooks.ErrUnavailable), errors.Is(err, openlibrary.ErrUnavailable),
		errors.Is(err, ErrUnavailable):
		return "temporary_failure", http.StatusServiceUnavailable, "temporarily_unavailable"
	default: // googlebooks.ErrRejected and anything unexpected
		return "internal_error", http.StatusInternalServerError, "internal_error"
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// ServeMux sends HEAD to GET routes too; a HEAD must not count as a lookup.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	start := time.Now()
	raw := r.PathValue("code")
	res, err := h.service.Lookup(r.Context(), raw)

	attrs := []slog.Attr{}
	var status int
	if err != nil {
		name, st, errCode := outcome(err)
		status = st
		code := res.ISBN13
		if code == "" {
			code = logCode(raw)
		}
		attrs = append(attrs, slog.String("code", code))
		if res.Source != "" {
			attrs = append(attrs, slog.String("source", string(res.Source)))
		}
		attrs = append(attrs, slog.String("outcome", name))
		if res.Fallback != "" {
			attrs = append(attrs, slog.String("open_library", res.Fallback))
		}
		if st >= 500 || st == http.StatusNotFound {
			attrs = append(attrs, slog.String("reason_detail", err.Error()))
		}
		writeJSON(w, status, map[string]string{"error": errCode})
	} else {
		status = http.StatusOK
		name := "catalog_hit"
		if res.Source != SourceCatalog {
			name = "fetched"
		}
		attrs = append(attrs, slog.String("code", res.Book.ISBN13), slog.String("source", string(res.Source)),
			slog.String("outcome", name))
		if res.Fallback != "" {
			attrs = append(attrs, slog.String("open_library", res.Fallback))
		}
		b := res.Book
		authors := b.Authors
		if authors == nil {
			authors = []string{}
		}
		writeJSON(w, status, bookJSON{
			ISBN13: b.ISBN13, ISBN10: b.ISBN10, Title: b.Title, Subtitle: b.Subtitle, Authors: authors,
			Publisher: b.Publisher, PublishedDate: b.PublishedDate, PageCount: b.PageCount,
			Language: b.Language, CoverURL: b.CoverURL, LookupCount: b.LookupCount,
			FirstSeen: b.FirstSeen.UTC().Format(time.RFC3339), Source: res.Source,
		})
	}
	attrs = append(attrs, slog.Int("status", status), slog.Int64("duration_ms", time.Since(start).Milliseconds()))
	h.logger.LogAttrs(r.Context(), slog.LevelInfo, "lookup", attrs...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the client may be gone; nothing useful to do
}

// logCode makes an untrusted code safe to log: control characters removed and
// cut to barcode.MaxLen characters.
func logCode(raw string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	if r := []rune(clean); len(r) > barcode.MaxLen {
		clean = string(r[:barcode.MaxLen])
	}
	return clean
}
