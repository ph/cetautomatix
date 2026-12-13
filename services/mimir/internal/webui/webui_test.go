package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

// asset returns one built file's name, of the given extension.
func asset(t *testing.T, ext string) string {
	t.Helper()
	entries, err := fs.ReadDir(dist, "dist/assets")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ext) {
			return e.Name()
		}
	}
	t.Fatalf("no %s file in dist/assets", ext)
	return ""
}

func TestPage(t *testing.T) {
	w := serve(t, http.MethodGet, "/")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `<div id="root">`) {
		t.Fatalf("status %d, body %.200s", w.Code, w.Body)
	}
	for h, want := range map[string]string{
		"Content-Type":            "text/html; charset=utf-8",
		"Content-Security-Policy": CSP,
		"Referrer-Policy":         "no-referrer",
		"X-Content-Type-Options":  "nosniff",
		"Cache-Control":           "no-cache",
	} {
		if got := w.Header().Get(h); got != want {
			t.Errorf("%s: %q, want %q", h, got, want)
		}
	}
	// The CSP forbids inline code: the page must load everything from files.
	body := w.Body.String()
	if strings.Contains(body, "<script>") || strings.Contains(body, "<style") || strings.Contains(body, " style=") {
		t.Errorf("index.html holds inline script or style:\n%s", body)
	}
}

func TestAssets(t *testing.T) {
	for ext, ctype := range map[string]string{".js": "text/javascript", ".css": "text/css"} {
		name := asset(t, ext)
		w := serve(t, http.MethodGet, "/assets/"+name)
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("%s: status %d", name, w.Code)
		}
		for h, want := range map[string]string{
			"Content-Security-Policy": CSP,
			"Referrer-Policy":         "no-referrer",
			"X-Content-Type-Options":  "nosniff",
			"Cache-Control":           "public, max-age=31536000, immutable",
		} {
			if got := w.Header().Get(h); got != want {
				t.Errorf("%s %s: %q, want %q", name, h, got, want)
			}
		}
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, ctype) {
			t.Errorf("%s Content-Type %q, want %s", name, got, ctype)
		}
	}
}

func TestNotFound(t *testing.T) {
	for _, path := range []string{"/assets/", "/assets/missing.js", "/assets/index.html",
		"/index.html", "/other", "/assets/x/y.js"} {
		w := serve(t, http.MethodGet, path)
		if w.Code != http.StatusNotFound || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
			t.Errorf("%s: %d %q, want a text/plain 404", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}
