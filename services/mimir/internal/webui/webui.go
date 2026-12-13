// Package webui serves the search page (spec 007): the Vite build of services/mimir/web,
// committed in dist/ and embedded, so running mimir needs no Node.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// CSP lets the page load only its own script, style and API, plus https covers (contracts/page.md).
const CSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' https:; " +
	"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Register adds the page at / and its files at /assets/ to mux.
func Register(mux *http.ServeMux) {
	assets, err := fs.Sub(dist, "dist/assets")
	if err != nil {
		panic(err) // dist/assets is embedded at build time; missing means a broken build
	}
	index, err := dist.ReadFile("dist/index.html")
	if err != nil {
		panic(err)
	}
	files := http.FileServerFS(assets)

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		headers(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index) // the client may be gone; nothing useful to do
	})
	mux.HandleFunc("GET /assets/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		// Only files: no directory listings, no index.html redirects.
		if strings.HasSuffix(r.URL.Path, "/") || name == "index.html" {
			http.NotFound(w, r)
			return
		}
		if _, err := fs.Stat(assets, name); err != nil {
			http.NotFound(w, r)
			return
		}
		headers(w)
		// File names carry a hash of their content, so a file never changes.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		r.URL.Path = "/" + name
		files.ServeHTTP(w, r)
	})
}

func headers(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", CSP)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}
