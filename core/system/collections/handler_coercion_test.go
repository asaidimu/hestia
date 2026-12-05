package collections_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/query"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"
	"github.com/asaidimu/go-anansi/v8/core/schema/meta"
	"github.com/stretchr/testify/require"

	"github.com/asaidimu/hestia/core/internal/testutil"
	"github.com/asaidimu/hestia/core/system/collections"
)

const coercionSchemaJSON = `{
  "name": "coercion_albums",
  "description": "Albums with numeric and blob-ref fields",
  "version": "1.0.0",
  "fields": {
    "title":    {"name": "title", "type": "string", "required": true},
    "artistId": {"name": "artistId", "type": "string", "required": true},
    "year":     {"name": "year", "type": "integer", "required": true},
    "cover":    {"name": "cover", "type": "object", "schema": {"id": "blobRef"}}
  },
  "schemas": {
    "blobRef": {
      "name": "blobRef",
      "fields": {
        "namespace": {"name": "namespace", "type": "string", "required": true},
        "key":       {"name": "key", "type": "string", "required": true}
      }
    }
  }
}`

// TestDocumentCreateCoercesJSONNumbers guards the regression where a document
// delivered over a Wails binding or a JSON HTTP body failed validation: JSON
// numbers arrive as float64, and the create handler used to build a schema-free
// document from the raw map, so an integer field (year) rejected 2026.0 and a
// nested blobRef object could not bind to its child schema.
func TestDocumentCreateCoercesJSONNumbers(t *testing.T) {
	ctx := context.Background()
	p := testutil.NewPersistence(t)

	s, err := definition.FromJSON([]byte(coercionSchemaJSON))
	require.NoError(t, err)
	meta.NormalizeSchema(s)
	_, err = p.CreateCollection(ctx, s)
	require.NoError(t, err)

	// Decode through encoding/json so numbers are float64, exactly as a
	// transport delivers them.
	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{
		"title": "Test Tones",
		"artistId": "artist-1",
		"year": 2026,
		"cover": {"namespace": "artwork", "key": "albums/x.png"}
	}`), &payload))
	require.IsType(t, float64(0), payload["year"])

	handler := collections.NewDocumentCreateHandler(p)
	res, err := handler(ctx, testMessage{
		name: "system:collections:document:create",
		ctx:  ctx,
		input: data.MustNewDocument(map[string]any{
			"arguments": map[string]any{"name": "coercion_albums"},
			"payload":   payload,
		}),
	})
	require.NoError(t, err)
	require.NotNil(t, res.Document)

	year, err := res.Document.Get("year")
	require.NoError(t, err)
	require.EqualValues(t, 2026, year)
}

// TestDocumentUpdateCoercesJSONNumbers covers the same coercion on the update
// path: a partial body carrying a float64 must update an integer field.
func TestDocumentUpdateCoercesJSONNumbers(t *testing.T) {
	ctx := context.Background()
	p := testutil.NewPersistence(t)

	s, err := definition.FromJSON([]byte(coercionSchemaJSON))
	require.NoError(t, err)
	meta.NormalizeSchema(s)
	_, err = p.CreateCollection(ctx, s)
	require.NoError(t, err)

	albums, err := p.Collection(ctx, "coercion_albums")
	require.NoError(t, err)
	created, err := albums.CreateOne(ctx, data.MustNewDocument(map[string]any{
		"title": "Test Tones", "artistId": "artist-1", "year": 2026,
	}))
	require.NoError(t, err)
	docID := created.Data.ID()

	handler := collections.NewDocumentUpdateHandler(p)
	_, err = handler(ctx, testMessage{
		name: "system:collections:document:update",
		ctx:  ctx,
		input: data.MustNewDocument(map[string]any{
			"arguments": map[string]any{"name": "coercion_albums", "doc_id": docID},
			"payload":   map[string]any{"year": float64(2027)},
		}),
	})
	require.NoError(t, err)

	empty := query.NewQueryBuilder().Build()
	updated, err := albums.Read(ctx, &empty)
	require.NoError(t, err)
	require.Len(t, updated.Data, 1)
	year, err := updated.Data[0].Get("year")
	require.NoError(t, err)
	require.EqualValues(t, 2027, year)
}
