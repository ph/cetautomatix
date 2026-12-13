package lookup

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/ph/cetautomatix/services/mimir/client"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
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
	newClient := func(t *testing.T, f *fakeFetcher) *client.ClientWithResponses {
		t.Helper()
		var logs bytes.Buffer
		srv := httptest.NewServer(newTestMux(newFakeCatalog(), f, &logs))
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
