// Package mimirtest serves a fake mimir for tests. Its answers are the examples in
// services/mimir/openapi.yaml, so the tool's tests can't drift from the API contract.
package mimirtest

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// Codes the fake answers with each status. Any other code gets 404.
const (
	Book        = "9780141036144" // 200, the Book example (source catalog, lookup_count 3)
	InvalidCode = "123"           // 400 invalid_code
	NotABook    = "036000291452"  // 422 not_supported
	Missing     = "9790999999997" // 404 not_found
	Unavailable = "9780000000503" // 503 temporarily_unavailable
	Broken      = "9780000000500" // 500 internal_error
)

var statusFor = map[string]int{
	Book:        http.StatusOK,
	InvalidCode: http.StatusBadRequest,
	NotABook:    http.StatusUnprocessableEntity,
	Missing:     http.StatusNotFound,
	Unavailable: http.StatusServiceUnavailable,
	Broken:      http.StatusInternalServerError,
}

// Examples loads the example body of each response of GET /lookup/{code}, by status.
func Examples(t testing.TB) map[int][]byte {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "services", "mimir", "openapi.yaml")
	doc, err := openapi3.NewLoader().LoadFromFile(path)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("validate %s: %v", path, err)
	}
	op := doc.Paths.Find("/lookup/{code}").Get
	out := map[int][]byte{}
	for status, ref := range op.Responses.Map() {
		code, err := strconv.Atoi(status)
		if err != nil {
			continue
		}
		mt := ref.Value.Content.Get("application/json")
		if mt == nil || mt.Example == nil {
			t.Fatalf("response %s has no JSON example", status)
		}
		body, err := json.Marshal(mt.Example)
		if err != nil {
			t.Fatalf("marshal example %s: %v", status, err)
		}
		out[code] = body
	}
	return out
}

// Server is a fake mimir on 127.0.0.1.
type Server struct {
	*httptest.Server
	Port     int
	requests chan string
}

// NewServer starts a fake mimir answering the codes above with the contract's examples. It is
// closed when the test ends.
func NewServer(t testing.TB) *Server {
	t.Helper()
	examples := Examples(t)
	s := &Server{requests: make(chan string, 1000)}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code, ok := strings.CutPrefix(r.URL.Path, "/lookup/")
		if !ok || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		s.requests <- code
		status, ok := statusFor[code]
		if !ok {
			status = http.StatusNotFound
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(examples[status])
	}))
	t.Cleanup(s.Close)
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	if s.Port, err = strconv.Atoi(u.Port()); err != nil {
		t.Fatal(err)
	}
	return s
}

// Requests returns the codes received so far, in order.
func (s *Server) Requests() []string {
	var out []string
	for {
		select {
		case c := <-s.requests:
			out = append(out, c)
		default:
			return out
		}
	}
}

// ClosedPort returns a port on 127.0.0.1 with nothing listening on it.
func ClosedPort(t testing.TB) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}
