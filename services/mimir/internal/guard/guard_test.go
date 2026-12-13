package guard

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuard(t *testing.T) {
	tests := []struct {
		name    string
		host    string
		headers map[string]string
		reason  string // "" means allowed
	}{
		{name: "mimir-cli by address", host: "127.0.0.1:8099"},
		{name: "localhost", host: "localhost:8099"},
		{name: "upper case", host: "LOCALHOST:8099"},
		{name: "ipv6", host: "[::1]:8099"},
		{name: "same origin", host: "localhost:8099", headers: map[string]string{"Sec-Fetch-Site": "same-origin"}},
		{name: "typed in the address bar", host: "127.0.0.1:8099", headers: map[string]string{"Sec-Fetch-Site": "none"}},
		{name: "own origin, older browser", host: "localhost:8099", headers: map[string]string{"Origin": "http://localhost:8099"}},

		{name: "rebound name", host: "evil.example:8099", reason: "host"},
		{name: "other port", host: "127.0.0.1:9999", reason: "host"},
		{name: "no port", host: "127.0.0.1", reason: "host"},
		{name: "suffix trick", host: "localhost.evil.example:8099", reason: "host"},
		{name: "empty host", host: "", reason: "host"},

		{name: "cross-site", host: "127.0.0.1:8099", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}, reason: "cross_site"},
		{name: "same-site", host: "127.0.0.1:8099", headers: map[string]string{"Sec-Fetch-Site": "same-site"}, reason: "cross_site"},
		{name: "unknown fetch site", host: "127.0.0.1:8099", headers: map[string]string{"Sec-Fetch-Site": "weird"}, reason: "cross_site"},
		{name: "foreign origin", host: "127.0.0.1:8099", headers: map[string]string{"Origin": "https://evil.example"}, reason: "cross_site"},
		{name: "null origin", host: "127.0.0.1:8099", headers: map[string]string{"Origin": "null"}, reason: "cross_site"},
		{name: "own host, other port origin", host: "localhost:8099", headers: map[string]string{"Origin": "http://localhost:9999"}, reason: "cross_site"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(http.StatusTeapot) })
			var logs bytes.Buffer
			h := New(next, "8099", slog.New(slog.NewJSONHandler(&logs, nil)))
			r := httptest.NewRequest(http.MethodGet, "/lookup/9780441013593?q=SECRET", nil)
			r.Host = tt.host
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if tt.reason == "" {
				if !called || w.Code != http.StatusTeapot || logs.Len() != 0 {
					t.Errorf("allowed request: called %v, status %d, logs %q", called, w.Code, logs.String())
				}
				return
			}
			if called || w.Code != http.StatusForbidden || w.Body.String() != "forbidden\n" ||
				w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Fatalf("refused request: called %v, status %d, body %q", called, w.Code, w.Body)
			}
			lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
			if len(lines) != 1 {
				t.Fatalf("%d log lines, want 1", len(lines))
			}
			var l map[string]any
			if err := json.Unmarshal([]byte(lines[0]), &l); err != nil {
				t.Fatal(err)
			}
			if l["msg"] != "rejected" || l["reason"] != tt.reason || l["path"] != "/lookup/9780441013593" || l["status"] != float64(403) {
				t.Errorf("log %v", l)
			}
			for _, leak := range []string{"evil.example", "SECRET", "null", ":9999"} {
				if strings.Contains(logs.String(), leak) {
					t.Errorf("log holds %q: %s", leak, logs.String())
				}
			}
		})
	}
}

func TestLogPath(t *testing.T) {
	if got := logPath("/a\nb\x1b"); got != "/ab" {
		t.Errorf("control characters: %q", got)
	}
	long := "/" + strings.Repeat("é", 40) // 81 bytes
	if got := logPath(long); len(got) > maxLoggedPath || strings.ToValidUTF8(got, "?") != got {
		t.Errorf("long path %q (%d bytes)", got, len(got))
	}
}
