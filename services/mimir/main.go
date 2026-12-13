// Command mimir looks up books by scanned barcode or ISBN, answering from a
// local SQLite catalog and fetching unknown books from Google Books.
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
	"github.com/ph/cetautomatix/services/mimir/internal/lookup"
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

	mux := http.NewServeMux()
	lookup.Register(mux, &lookup.Service{
		Catalog: store,
		Fetcher: &googlebooks.Client{APIKey: c.apiKey},
	}, logger)
	srv := newServer(c.port, mux)

	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	logger.Info("listening", "addr", ln.Addr().String(), "catalog", c.dbPath)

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
