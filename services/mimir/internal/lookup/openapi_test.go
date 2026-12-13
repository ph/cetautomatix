package lookup

import (
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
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
