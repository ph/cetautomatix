package guard

import (
	"log/slog"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxLoggedPath = 64

type guard struct {
	next    http.Handler
	hosts   map[string]bool // allowed Host values, lower case
	origins map[string]bool // allowed Origin values, lower case
	logger  *slog.Logger
}

// New wraps next so that every request must name mimir on the loopback interface
// (localhost, 127.0.0.1 or [::1] with port) and must not be one a browser marks as sent on
// behalf of another site. Tools that aren't browsers send neither Sec-Fetch-Site nor Origin
// and only need the right Host. Refusals answer a plain-text 403 and log one line.
func New(next http.Handler, port string, logger *slog.Logger) http.Handler {
	g := &guard{next: next, hosts: map[string]bool{}, origins: map[string]bool{}, logger: logger}
	for _, h := range []string{"localhost", "127.0.0.1", "[::1]"} {
		hp := h + ":" + port
		g.hosts[hp] = true
		g.origins["http://"+hp] = true
	}
	return g
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if reason := g.check(r); reason != "" {
		// Host, Origin and the query string are chosen by whoever sent the request: never logged.
		g.logger.Warn("rejected", "reason", reason, "method", r.Method, "path", logPath(r.URL.Path), "status", http.StatusForbidden)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("forbidden\n"))
		return
	}
	g.next.ServeHTTP(w, r)
}

func (g *guard) check(r *http.Request) string {
	if !g.hosts[strings.ToLower(r.Host)] {
		return "host"
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return "cross_site"
	case "same-origin", "none":
		return ""
	case "":
		// An older browser: fall back on Origin when it sends one.
		if o, ok := r.Header["Origin"]; ok && (len(o) != 1 || !g.origins[strings.ToLower(o[0])]) {
			return "cross_site"
		}
		return ""
	default:
		return "cross_site" // an unknown value: be safe
	}
}

// logPath makes a request path safe and short to log.
func logPath(p string) string {
	p = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, p)
	if len(p) > maxLoggedPath {
		p = p[:maxLoggedPath]
		for len(p) > 0 && !utf8.ValidString(p) {
			p = p[:len(p)-1]
		}
	}
	return p
}
