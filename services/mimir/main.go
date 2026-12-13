// Command mimir looks up books by scanned barcode or ISBN, answering from a
// local SQLite catalog and fetching unknown books from Google Books, or from Open Library when
// Google Books has no entry (spec 005).
//
// It listens on 127.0.0.1 only: it has no access control (spec FR-012, FR-014).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
	"github.com/ph/cetautomatix/services/mimir/internal/guard"
	"github.com/ph/cetautomatix/services/mimir/internal/lookup"
	"github.com/ph/cetautomatix/services/mimir/internal/openlibrary"
	"github.com/ph/cetautomatix/services/mimir/internal/search"
	"github.com/ph/cetautomatix/services/mimir/internal/webui"
)

const shutdownTimeout = 5 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv, os.Stdout); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("mimir stopped", "error", err.Error())
		os.Exit(1)
	}
}

type config struct {
	apiKey string
	dbPath string
	port   string
	// olContact is the optional address sent to Open Library (spec 005 FR-013); never logged.
	olContact string
}

func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		apiKey: strings.TrimSpace(getenv("GOOGLE_BOOKS_API_KEY")),
		dbPath: getenv("MIMIR_DB"),
		port:   getenv("MIMIR_PORT"),
	}
	if c.apiKey == "" {
		return config{}, errors.New("required environment variable GOOGLE_BOOKS_API_KEY is not set")
	}
	contact, err := openlibrary.ValidateContact(getenv("MIMIR_OPENLIBRARY_CONTACT"))
	if err != nil { // the message never holds the value
		return config{}, errors.New("environment variable MIMIR_OPENLIBRARY_CONTACT is not a valid contact: " +
			"1–254 characters, no control characters or ( ) ;")
	}
	c.olContact = contact
	if c.dbPath == "" {
		c.dbPath = "mimir.db"
	}
	if c.port == "" {
		c.port = "8080"
	}
	return c, nil
}

// newServer listens on the loopback interface only (spec FR-014).
func newServer(port string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              net.JoinHostPort("127.0.0.1", port),
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
}

func run(ctx context.Context, getenv func(string) string, stdout io.Writer) error {
	logger := slog.New(slog.NewJSONHandler(stdout, nil))
	c, err := loadConfig(getenv)
	if err != nil {
		return err
	}

	store, err := catalog.Open(ctx, c.dbPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			logger.Warn("close catalog", "error", err.Error())
		}
	}()
	// Searches read through their own handle, so they never wait for or delay a lookup.
	reader, err := catalog.OpenReadOnly(ctx, c.dbPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := reader.Close(); err != nil {
			logger.Warn("close catalog reader", "error", err.Error())
		}
	}()

	mux := http.NewServeMux()
	lookup.Register(mux, &lookup.Service{
		Catalog:  store,
		Fetcher:  &googlebooks.Client{APIKey: c.apiKey},
		Fallback: &openlibrary.Client{Contact: c.olContact},
	}, logger)
	search.Register(mux, reader, logger)
	webui.Register(mux)
	srv := newServer(c.port, nil)

	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	// The guard needs the real port (MIMIR_PORT may be 0) to recognise mimir's own address.
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("listen address: %w", err)
	}
	srv.Handler = guard.New(mux, port, logger)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	contact := "unset" // never the address itself
	if c.olContact != "" {
		contact = "set"
	}
	logger.Info("listening", "addr", ln.Addr().String(), "catalog", c.dbPath, "open_library_contact", contact)

	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	logger.Info("stopped")
	return nil
}
