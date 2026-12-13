package search

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

// Register adds GET /search to mux.
func Register(mux *http.ServeMux, c Catalog, logger *slog.Logger) {
	mux.Handle("GET /search", &handler{catalog: c, logger: logger})
}

type handler struct {
	catalog Catalog
	logger  *slog.Logger
}

type resultJSON struct {
	CatalogSize int        `json:"catalog_size"`
	Matches     int        `json:"matches"`
	Books       []bookJSON `json:"books"`
}

type bookJSON struct {
	ISBN13        string   `json:"isbn13"`
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle"`
	Authors       []string `json:"authors"`
	Publisher     string   `json:"publisher"`
	PublishedDate string   `json:"published_date"`
	CoverURL      string   `json:"cover_url"`
	LookupCount   int      `json:"lookup_count"`
}

type errorJSON struct {
	Error string `json:"error"`
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// ServeMux sends HEAD to GET routes too; only GET is described.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	start := time.Now()
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	// r.URL.Query drops a pair it can't decode; the query is never logged (spec 007 FR-012).
	res, err := Run(r.Context(), h.catalog, r.URL.Query().Get("q"))
	var status int
	outcome := "ok"
	attrs := []slog.Attr{}
	switch {
	case errors.Is(err, ErrInvalidQuery):
		status, outcome = http.StatusBadRequest, "invalid_query"
		writeJSON(w, status, errorJSON{Error: "invalid_query"})
	case err != nil:
		status, outcome = http.StatusServiceUnavailable, "temporary_failure"
		attrs = append(attrs, slog.String("reason_detail", err.Error()))
		writeJSON(w, status, errorJSON{Error: "temporarily_unavailable"})
	default:
		status = http.StatusOK
		out := resultJSON{CatalogSize: res.CatalogSize, Matches: res.Matches, Books: make([]bookJSON, 0, len(res.Books))}
		for _, b := range res.Books {
			out.Books = append(out.Books, toJSON(b))
		}
		writeJSON(w, status, out)
	}
	if res.Mode != "" {
		attrs = append(attrs, slog.String("mode", res.Mode))
	}
	attrs = append(attrs, slog.String("outcome", outcome), slog.Int("matches", res.Matches),
		slog.Int("status", status), slog.Int64("duration_ms", time.Since(start).Milliseconds()))
	h.logger.LogAttrs(r.Context(), slog.LevelInfo, "search", attrs...)
}

func toJSON(b catalog.Book) bookJSON {
	authors := b.Authors
	if authors == nil {
		authors = []string{}
	}
	return bookJSON{ISBN13: b.ISBN13, Title: b.Title, Subtitle: b.Subtitle, Authors: authors,
		Publisher: b.Publisher, PublishedDate: b.PublishedDate, CoverURL: b.CoverURL, LookupCount: b.LookupCount}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the client may be gone; nothing useful to do
}
