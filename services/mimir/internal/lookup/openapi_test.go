package lookup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"

	"github.com/ph/cetautomatix/services/mimir/client"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
	"github.com/ph/cetautomatix/services/mimir/internal/openlibrary"
)

// specPath is the API description, relative to this package (spec 004).
const specPath = "../../openapi.yaml"

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile(specPath)
	if err != nil {
		t.Fatalf("load %s: %v", specPath, err)
	}
	return doc
}

func TestOpenAPIValid(t *testing.T) {
	doc := loadSpec(t)
	if err := doc.Validate(t.Context()); err != nil {
		t.Fatalf("%s is not valid OpenAPI: %v", specPath, err)
	}
	if doc.OpenAPI != "3.0.3" {
		t.Errorf("openapi version %q, want 3.0.3", doc.OpenAPI)
	}
}

// TestOpenAPIStrictSchemas makes every answer field required and forbids
// undocumented ones, so a field in only one of service and description fails
// TestHandlerMatchesOpenAPI (spec FR-004). The code parameter has no client-side
// constraints, so the service alone validates codes (research R6).
func TestOpenAPIStrictSchemas(t *testing.T) {
	doc := loadSpec(t)
	for _, name := range []string{"Book", "Error"} {
		ref := doc.Components.Schemas[name]
		if ref == nil || ref.Value == nil {
			t.Fatalf("schema %s missing", name)
		}
		s := ref.Value
		var props []string
		for p := range s.Properties {
			props = append(props, p)
		}
		slices.Sort(props)
		req := slices.Sorted(slices.Values(s.Required))
		if !slices.Equal(props, req) {
			t.Errorf("%s: required %v, want every property %v", name, req, props)
		}
		if s.AdditionalProperties.Has == nil || *s.AdditionalProperties.Has {
			t.Errorf("%s: additionalProperties must be false", name)
		}
		for p, pr := range s.Properties {
			if pr.Value.Nullable {
				t.Errorf("%s.%s: must not be nullable", name, p)
			}
		}
	}

	op := lookupOperation(t, doc)
	p := op.Parameters.GetByInAndName("path", "code")
	if p == nil {
		t.Fatal("parameter code missing")
	}
	cs := p.Schema.Value
	if cs.Pattern != "" || cs.MinLength != 0 || cs.MaxLength != nil {
		t.Errorf("code must have no pattern or length limit, got pattern=%q min=%d max=%v",
			cs.Pattern, cs.MinLength, cs.MaxLength)
	}
}

func lookupOperation(t *testing.T, doc *openapi3.T) *openapi3.Operation {
	t.Helper()
	item := doc.Paths.Value("/lookup/{code}")
	if item == nil || item.Get == nil {
		t.Fatal("GET /lookup/{code} missing")
	}
	if len(doc.Paths.Map()) != 1 || len(item.Operations()) != 1 {
		t.Errorf("want exactly one path with one operation, got %d paths, %d operations",
			len(doc.Paths.Map()), len(item.Operations()))
	}
	return item.Get
}

// TestGeneratedClient drives the real handler through the client generated from
// the description (spec US1): typed books and typed error codes, no manual parsing.
func TestGeneratedClient(t *testing.T) {
	newClient := func(t *testing.T, f *fakeFetcher, fallback ...*fakeFetcher) *client.ClientWithResponses {
		t.Helper()
		var logs bytes.Buffer
		mux := newTestMux(newFakeCatalog(), f, &logs)
		if len(fallback) > 0 {
			mux = newFallbackMux(newFakeCatalog(), f, fallback[0], &logs)
		}
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		c, err := client.NewClientWithResponses(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	t.Run("book", func(t *testing.T) {
		c := newClient(t, &fakeFetcher{book: catalog.Book{
			Title: "Nineteen Eighty-Four", Authors: []string{"George Orwell"},
		}})
		for i, want := range []struct {
			source client.BookSource
			count  int
		}{{client.GoogleBooks, 1}, {client.Catalog, 2}} {
			r, err := c.LookupBookWithResponse(t.Context(), "9780141036144")
			if err != nil {
				t.Fatal(err)
			}
			if r.StatusCode() != http.StatusOK || r.JSON200 == nil {
				t.Fatalf("lookup %d: status %d, body %s", i+1, r.StatusCode(), r.Body)
			}
			b := r.JSON200
			if b.Title != "Nineteen Eighty-Four" || !slices.Equal(b.Authors, []string{"George Orwell"}) ||
				b.Isbn13 != "9780141036144" || b.Source != want.source || b.LookupCount != want.count {
				t.Errorf("lookup %d: got %+v, want source %s count %d", i+1, b, want.source, want.count)
			}
		}
	})

	t.Run("book from Open Library", func(t *testing.T) {
		c := newClient(t, &fakeFetcher{err: googlebooks.ErrNotFound},
			&fakeFetcher{book: catalog.Book{Title: "Idéfix", Authors: []string{"René Goscinny"}}})
		for i, want := range []struct {
			source client.BookSource
			count  int
		}{{client.OpenLibrary, 1}, {client.Catalog, 2}} {
			r, err := c.LookupBookWithResponse(t.Context(), "9782014002003")
			if err != nil {
				t.Fatal(err)
			}
			if r.JSON200 == nil || r.JSON200.Source != want.source || r.JSON200.LookupCount != want.count ||
				r.JSON200.Isbn10 != "2014002002" {
				t.Errorf("lookup %d: status %d body %s, want source %s count %d", i+1, r.StatusCode(), r.Body, want.source, want.count)
			}
		}
	})

	for _, tc := range []struct {
		name   string
		code   string
		err    error
		status int
		want   client.ErrorError
		body   func(*client.LookupBookResponse) *client.Error
	}{
		{"invalid", "123", nil, 400, client.InvalidCode, func(r *client.LookupBookResponse) *client.Error { return r.JSON400 }},
		{"not a book", "036000291452", nil, 422, client.NotSupported, func(r *client.LookupBookResponse) *client.Error { return r.JSON422 }},
		{"not found", "9780141036144", googlebooks.ErrNotFound, 404, client.NotFound, func(r *client.LookupBookResponse) *client.Error { return r.JSON404 }},
		{"unavailable", "9780141036144", googlebooks.ErrUnavailable, 503, client.TemporarilyUnavailable, func(r *client.LookupBookResponse) *client.Error { return r.JSON503 }},
		{"rejected", "9780141036144", googlebooks.ErrRejected, 500, client.InternalError, func(r *client.LookupBookResponse) *client.Error { return r.JSON500 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(t, &fakeFetcher{err: tc.err})
			r, err := c.LookupBookWithResponse(t.Context(), tc.code)
			if err != nil {
				t.Fatal(err)
			}
			e := tc.body(r)
			if r.StatusCode() != tc.status || e == nil || e.Error != tc.want {
				t.Errorf("status %d, error %+v, want %d %s (body %s)", r.StatusCode(), e, tc.status, tc.want, r.Body)
			}
		})
	}
}

// outcomeCase is one answer the service can give, driven through the real routes.
type outcomeCase struct {
	name  string
	code  string
	book  catalog.Book
	err   error
	prime bool // look the code up once first, so the checked answer comes from the catalog
	// fallback, when set, makes Open Library; err should then be googlebooks.ErrNotFound.
	fallback func() *fakeFetcher
}

// outcomeCases covers every outcome of GET /lookup/{code}. TestOpenAPICoverage
// fails if the description declares a status or enum value no case produces.
var outcomeCases = []outcomeCase{
	{name: "fetched", code: "9780141036144", book: catalog.Book{Title: "T", Authors: []string{"A"}}},
	{name: "catalog hit", code: "9780141036144", book: catalog.Book{Title: "T"}, prime: true},
	{name: "no details", code: "9791032305690", book: catalog.Book{}},
	{name: "invalid", code: "123"},
	{name: "not a book", code: "036000291452"},
	{name: "not found", code: "9780141036144", err: googlebooks.ErrNotFound},
	{name: "unavailable", code: "9780141036144", err: googlebooks.ErrUnavailable},
	{name: "rejected", code: "9780141036144", err: googlebooks.ErrRejected},
	{name: "open library", code: "9782014002003", err: googlebooks.ErrNotFound,
		fallback: func() *fakeFetcher {
			return &fakeFetcher{book: catalog.Book{Title: "Idéfix", Authors: []string{"René Goscinny"}}}
		}},
	{name: "neither has it", code: "9791099999993", err: googlebooks.ErrNotFound,
		fallback: func() *fakeFetcher { return &fakeFetcher{err: openlibrary.ErrNotFound} }},
	{name: "open library unavailable", code: "9782014002003", err: googlebooks.ErrNotFound,
		fallback: func() *fakeFetcher { return &fakeFetcher{err: openlibrary.ErrUnavailable} }},
}

// answer runs one case and returns the recorded answer.
func (c outcomeCase) answer(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	var logs bytes.Buffer
	mux := newTestMux(newFakeCatalog(), &fakeFetcher{book: c.book, err: c.err}, &logs)
	if c.fallback != nil {
		mux = newFallbackMux(newFakeCatalog(), &fakeFetcher{book: c.book, err: c.err}, c.fallback(), &logs)
	}
	if c.prime {
		get(t, mux, http.MethodGet, "/lookup/"+c.code)
	}
	return get(t, mux, http.MethodGet, "/lookup/"+c.code)
}

// TestHandlerMatchesOpenAPI checks every answer's status, content type and body
// against the description (spec US2, FR-007).
func TestHandlerMatchesOpenAPI(t *testing.T) {
	doc := loadSpec(t)
	op := lookupOperation(t, doc)
	route := &routers.Route{Spec: doc, Path: "/lookup/{code}", PathItem: doc.Paths.Value("/lookup/{code}"),
		Method: http.MethodGet, Operation: op}
	for _, c := range outcomeCases {
		t.Run(c.name, func(t *testing.T) {
			w := c.answer(t)
			req := httptest.NewRequest(http.MethodGet, "/lookup/"+c.code, nil)
			in := &openapi3filter.ResponseValidationInput{
				RequestValidationInput: &openapi3filter.RequestValidationInput{
					Request: req, PathParams: map[string]string{"code": c.code}, Route: route,
				},
				Status:  w.Code,
				Header:  w.Header(),
				Options: &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true},
			}
			in.SetBodyBytes(w.Body.Bytes())
			if err := openapi3filter.ValidateResponse(t.Context(), in); err != nil {
				t.Errorf("answer %d %s does not match %s:\n%v", w.Code, w.Body, specPath, err)
			}
		})
	}
}

// TestOpenAPICoverage is the reverse check: every status, error code and source
// the description declares must be produced by the service, and nothing else may be.
func TestOpenAPICoverage(t *testing.T) {
	doc := loadSpec(t)
	declaredStatus := map[string]bool{}
	for s := range lookupOperation(t, doc).Responses.Map() {
		declaredStatus[s] = true
	}
	declaredError := enumSet(t, doc, "Error", "error")
	declaredSource := enumSet(t, doc, "Book", "source")

	gotStatus, gotError, gotSource := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range outcomeCases {
		w := c.answer(t)
		gotStatus[strconv.Itoa(w.Code)] = true
		var body struct {
			Error  string `json:"error"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: body is not JSON: %s", c.name, w.Body)
		}
		if body.Error != "" {
			gotError[body.Error] = true
		}
		if body.Source != "" {
			gotSource[body.Source] = true
		}
	}
	compareSets(t, "status", declaredStatus, gotStatus)
	compareSets(t, "error code", declaredError, gotError)
	compareSets(t, "source", declaredSource, gotSource)
}

func enumSet(t *testing.T, doc *openapi3.T, schema, prop string) map[string]bool {
	t.Helper()
	p := doc.Components.Schemas[schema].Value.Properties[prop]
	if p == nil || len(p.Value.Enum) == 0 {
		t.Fatalf("%s.%s has no enum", schema, prop)
	}
	out := map[string]bool{}
	for _, v := range p.Value.Enum {
		out[fmt.Sprint(v)] = true
	}
	return out
}

func compareSets(t *testing.T, what string, declared, produced map[string]bool) {
	t.Helper()
	for v := range declared {
		if !produced[v] {
			t.Errorf("%s %q is in %s but the service never produces it", what, v, specPath)
		}
	}
	for v := range produced {
		if !declared[v] {
			t.Errorf("the service produces %s %q, which %s does not declare", what, v, specPath)
		}
	}
}

// TestPlainTextAnswers checks the answers that can't be operation responses and
// are described in words instead (research R5).
func TestPlainTextAnswers(t *testing.T) {
	var logs bytes.Buffer
	mux := newTestMux(newFakeCatalog(), &fakeFetcher{}, &logs)
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/lookup/9780141036144", http.StatusMethodNotAllowed},
		{http.MethodHead, "/lookup/9780141036144", http.StatusMethodNotAllowed},
		{http.MethodGet, "/nope", http.StatusNotFound},
	} {
		w := get(t, mux, tc.method, tc.path)
		if w.Code != tc.status || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
			t.Errorf("%s %s: %d %q, want %d text/plain", tc.method, tc.path, w.Code, w.Header().Get("Content-Type"), tc.status)
		}
		if tc.status == http.StatusMethodNotAllowed && w.Header().Get("Allow") == "" {
			t.Errorf("%s %s: no Allow header", tc.method, tc.path)
		}
	}
	desc := loadSpec(t).Info.Description
	for _, want := range []string{"405", "404", "text/plain"} {
		if !strings.Contains(desc, want) {
			t.Errorf("info.description must mention %q", want)
		}
	}
}
