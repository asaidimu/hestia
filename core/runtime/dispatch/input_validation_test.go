package dispatch_test

import (
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"

	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

type inputValidationProfile struct {
	Name string `anansi:"name,required=true" json:"name"`
}

type inputValidationPayload struct {
	Key    string                  `anansi:"key,required=true" json:"key"`
	Size   int64                   `anansi:"size" json:"size"`
	Nested *inputValidationProfile `anansi:"nested" json:"nested"`
}

// ValidateInputDocument validates container-backed documents (the shape every
// HTTP/Wails input takes) through the container-native lane instead of
// materializing ToMap() first. The verdict must match the map lane exactly,
// including nested field type checks, or requests would be accepted/rejected
// differently depending on the transport.
func TestValidateInputDocumentContainerLaneMatchesMapLane(t *testing.T) {
	schema := dispatch.SchemaFromTypeWithTag[inputValidationPayload]("input")
	reference, err := definition.NewDocumentValidator(schema, definition.PredicateMap{})
	if err != nil {
		t.Fatalf("NewDocumentValidator: %v", err)
	}

	cases := map[string]map[string]any{
		"valid":         {"key": "tracks/a.wav", "size": int64(10)},
		"missing-field": {"size": int64(10)},
		"nested-object": {"key": "tracks/a.wav", "nested": map[string]any{"name": "profile"}},
	}

	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			doc := containerDocument(t, schema, values)
			if doc.AsContainer() == nil {
				t.Fatal("expected a container-backed document so the fast lane is exercised")
			}

			gotIssues, gotOK := dispatch.ValidateInputDocument(schema, doc)
			wantIssues, wantOK := reference.ValidateLoose(doc.ToMap())
			doc.Release()

			if gotOK != wantOK {
				t.Fatalf("verdict mismatch: container lane ok=%v (issues %+v), map lane ok=%v (issues %+v)",
					gotOK, gotIssues, wantOK, wantIssues)
			}
			if len(gotIssues) != len(wantIssues) {
				t.Fatalf("issue count mismatch: container lane %+v, map lane %+v", gotIssues, wantIssues)
			}
		})
	}
}

// containerDocument builds a schema-bound document without going through the
// input envelope, so the test asserts the container lane directly.
func containerDocument(t *testing.T, schema *definition.Schema, values map[string]any) *document.Document {
	t.Helper()
	pool, err := document.NewDocumentPool(schema)
	if err != nil {
		t.Fatalf("NewDocumentPool: %v", err)
	}
	doc, err := pool.New()
	if err != nil {
		t.Fatalf("pool.New: %v", err)
	}
	for k, v := range values {
		if err := doc.Set(k, v); err != nil {
			t.Fatalf("doc.Set(%q): %v", k, err)
		}
	}
	return doc
}
