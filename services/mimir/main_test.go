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
	if c.apiKey != "k" || c.dbPath != "mimir.db" || c.port != "8080" || c.olContact != "" {
		t.Errorf("config %+v", c)
	}
}

// TestLoadConfigContact checks MIMIR_OPENLIBRARY_CONTACT (spec 005 FR-013): trimmed when valid,
// and a bad value stops startup with an error that names the variable but not the value.
func TestLoadConfigContact(t *testing.T) {
	for _, tt := range []struct {
		name, value, want string
		ok                bool
	}{
		{"trimmed", " me@example.org ", "me@example.org", true},
		{"blank is unset", "  ", "", true},
		{"parenthesis", "a) b", "", false},
		{"newline", "me@example.org\nX-Evil: 1", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := loadConfig(env(map[string]string{"GOOGLE_BOOKS_API_KEY": "k", "MIMIR_OPENLIBRARY_CONTACT": tt.value}))
			if tt.ok {
				if err != nil || c.olContact != tt.want {
					t.Errorf("contact %q, err %v; want %q", c.olContact, err, tt.want)
				}
				return
			}
			if err == nil {
				t.Fatal("no error")
			}
			if !strings.Contains(err.Error(), "MIMIR_OPENLIBRARY_CONTACT") || strings.Contains(err.Error(), strings.TrimSpace(tt.value)) {
				t.Errorf("error %q must name the variable and not hold the value", err)
			}
		})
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
			// The address must reach the User-Agent only, never the logs.
			"MIMIR_OPENLIBRARY_CONTACT": "me@example.org",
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

	// The guard (spec 007 FR-009): a browser request from another site is refused, the same
	// request from a tool is not.
	cross, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+"/lookup/12345", nil)
	if err != nil {
		t.Fatal(err)
	}
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if resp, err := http.DefaultClient.Do(cross); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site request: %v, %v; want 403", resp, err)
	} else {
		_ = resp.Body.Close()
	}
	if resp, err := http.Get("http://localhost:" + port + "/lookup/12345"); err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("localhost request: status %d, want 400", resp.StatusCode)
		}
	}

	// The search page (spec 007), through the guard.
	if resp, err := http.Get("http://127.0.0.1:" + port + "/"); err != nil {
		t.Errorf("page: %v", err)
	} else {
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") ||
			!strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("page: %d %q, CSP %q", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Security-Policy"))
		}
	}

	// net/http's Shutdown counts a connection that hasn't sent a request as busy for its first
	// 5 s, which is mimir's whole shutdown limit; the client's pool can hold such a spare one.
	http.DefaultClient.CloseIdleConnections()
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
	if !strings.Contains(logs.String(), `"open_library_contact":"set"`) || strings.Contains(logs.String(), "me@example.org") {
		t.Errorf("logs must say open_library_contact=set and never hold the address: %s", logs.String())
	}
}
