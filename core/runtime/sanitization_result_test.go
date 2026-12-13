package runtime

import (
	"context"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/document"

	"github.com/asaidimu/hestia/core/abstract"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

type sanitizeTestPayload struct {
	Name string `anansi:"name" json:"name"`
}

// The sanitization dispatcher is the single sanitize point: it replaces every
// result document with its sanitized clone and returns the superseded original
// to the pool immediately. Previously the original was leaked (result.Release
// only sees the clone) and the HTTP serializer cloned it again.
func TestSanitizationDispatcherReleasesSupersededOriginals(t *testing.T) {
	schema := dispatch.SchemaFromTypeWithTag[sanitizeTestPayload]("input")
	pool, err := document.NewDocumentPool(schema)
	if err != nil {
		t.Fatalf("NewDocumentPool: %v", err)
	}
	newDoc := func(name string) *document.Document {
		d, err := pool.New()
		if err != nil {
			t.Fatalf("pool.New: %v", err)
		}
		if err := d.Set("name", name); err != nil {
			t.Fatalf("doc.Set: %v", err)
		}
		return d
	}

	single := newDoc("single")
	first, second := newDoc("first"), newDoc("second")
	pageFirst, pageSecond := newDoc("page-first"), newDoc("page-second")

	res := &abstract.Result{
		Kind:      abstract.ResultKindDocument,
		Document:  single,
		Documents: []*document.Document{first, second},
		Page:      &abstract.Page{Documents: []*document.Document{pageFirst, pageSecond}},
	}

	d := NewSanitizationDispatcher(&captureDispatcher{completeWith: res})
	if err := d.Send(context.Background(), &fakeMessage{name: "system:users:user:get", ctx: context.Background()}, func(context.Context, *abstract.Result, error) {}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	for name, original := range map[string]*document.Document{
		"document": single, "documents[0]": first, "documents[1]": second,
		"page[0]": pageFirst, "page[1]": pageSecond,
	} {
		if original.AsContainer() != nil {
			t.Errorf("%s: superseded original was not released back to its pool", name)
		}
	}

	if res.Document == nil || res.Document.AsContainer() == nil || res.Document == single {
		t.Fatal("single document was not replaced with a live sanitized clone")
	}
	if len(res.Documents) != 2 || res.Documents[0] == first || res.Documents[1] == second {
		t.Fatal("document slice was not replaced with sanitized clones")
	}
	if res.Page == nil || len(res.Page.Documents) != 2 || res.Page.Documents[0] == pageFirst {
		t.Fatal("page documents were not replaced with sanitized clones")
	}

	res.Release()
}
