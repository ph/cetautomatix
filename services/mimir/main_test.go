package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestRunRequiresAPIKey(t *testing.T) {
	for _, key := range []string{"", "  \n"} {
		err := run(context.Background(), env(map[string]string{"GOOGLE_BOOKS_API_KEY": key}), &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "GOOGLE_BOOKS_API_KEY") {
			t.Errorf("key %q: err = %v, want it to name GOOGLE_BOOKS_API_KEY", key, err)
		}
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	c, err := loadConfig(env(map[string]string{"GOOGLE_BOOKS_API_KEY": "k\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.apiKey != "k" || c.dbPath != "mimir.db" || c.port != "8080" {
		t.Errorf("config %+v", c)
	}
}

func TestServerListensOnLoopbackOnly(t *testing.T) {
	host, port, err := net.SplitHostPort(newServer("8080", nil).Addr)
	if err != nil || host != "127.0.0.1" || port != "8080" {
		t.Errorf("addr host %q port %q, err %v; want 127.0.0.1:8080", host, port, err)
	}
}

func TestRunServesAndStops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	var logs bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, env(map[string]string{
			"GOOGLE_BOOKS_API_KEY": "k",
			"MIMIR_DB":             filepath.Join(t.TempDir(), "mimir.db"),
			"MIMIR_PORT":           port,
		}), &logs)
	}()

	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+"/lookup/12345", nil)
	if err != nil {
		t.Fatal(err)
	}
	var resp *http.Response
	for range 50 {
		if resp, err = http.DefaultClient.Do(req); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("server never answered: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status %d, want 400", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not stop")
	}
	if !strings.Contains(logs.String(), `"msg":"stopped"`) {
		t.Errorf("logs: %s", logs.String())
	}
}
