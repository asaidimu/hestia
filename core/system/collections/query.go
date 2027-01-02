package collections

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	persistence "github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/query"
	"github.com/asaidimu/go-anansi/v8/core/schema"

	"github.com/asaidimu/hestia/core/abstract"
	usersmodel "github.com/asaidimu/hestia/core/system/users/model"
	"go.uber.org/zap"
)

func IsSystemCollection(name string) bool {
	return len(name) > 2 && name[0] == '_' && name[len(name)-1] == '_'
}

// parseCollectionQuery decodes a QDSL query document carried in a message
// payload. The canonical filter key is "filters" (plural, matching
// core/query and the TypeScript QueryDSL type); a singular "filter" is
// accepted as a deprecated alias and normalized before parsing because the
// query parser silently drops unknown top-level keys — without this, a
// singular filter is ignored and the query returns everything.
func parseCollectionQuery(raw any) (*query.Query, error) {
	body, err := json.Marshal(raw)
	if err != nil || len(body) == 0 {
		return nil, err
	}
	var shaped map[string]any
	if err := json.Unmarshal(body, &shaped); err == nil && shaped != nil {
		if _, ok := shaped["filters"]; !ok {
			if singular, ok := shaped["filter"]; ok && singular != nil {
				shaped["filters"] = singular
				delete(shaped, "filter")
				normalized, err := json.Marshal(shaped)
				if err == nil {
					body = normalized
				}
			}
		}
	}
	return query.FromBytes(body)
}

type CollectionMeta struct {
	Name    string         `json:"name"`
	Schema  *schema.Schema `json:"schema,omitempty"`
	Created string         `json:"created"`
	Updated string         `json:"updated"`
}

type QueryCommand struct {
	ctx        context.Context
	Collection string
	QDSL       *query.Query
}

func NewQueryCommand(ctx context.Context, collection string, q *query.Query) QueryCommand {
	return QueryCommand{ctx: ctx, Collection: collection, QDSL: q}
}

func (q QueryCommand) QueryName() string        { return "collections:document:query" }
func (q QueryCommand) Context() context.Context { return q.ctx }
func (q QueryCommand) ResourceContext() any     { return map[string]any{"collection": q.Collection} }

func NewCollectionListHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		names, err := persist.ListCollections(ctx)
		if err != nil {
			return nil, fmt.Errorf("list collections: %w", err)
		}

		metas := make([]CollectionMeta, 0, len(names))
		now := time.Now().UTC().Format(time.RFC3339)
		for _, name := range names {
			if IsSystemCollection(name) {
				continue
			}
			s, err := persist.Schema(ctx, name)
			if err != nil {
				continue
			}
			metas = append(metas, CollectionMeta{
				Name:    name,
				Schema:  s,
				Created: now,
				Updated: now,
			})
		}

		docs := make([]*document.Document, 0, len(metas))
		for _, meta := range metas {
			doc, err := document.New(&CollectionMetaView{
				Name:    meta.Name,
				Schema:  meta.Schema.AsMap(),
				Created: meta.Created,
				Updated: meta.Updated,
			}).Document()
			if err != nil {
				return nil, err
			}
			docs = append(docs, doc)
		}

		return &abstract.Result{
			Page: &abstract.Page{Documents: docs},
		}, nil
	}
}

func NewCollectionGetHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)

		s, err := persist.Schema(ctx, name)
		if err != nil {
			return &abstract.Result{}, nil
		}
		if s == nil {
			return &abstract.Result{}, nil
		}

		now := time.Now().UTC().Format(time.RFC3339)
		resultDoc, err := document.New(&CollectionMetaView{
			Name:    name,
			Schema:  s.AsMap(),
			Created: now,
			Updated: now,
		}).Document()
		if err != nil {
			return nil, err
		}
		return &abstract.Result{Document: resultDoc}, nil
	}
}

func NewNamedCollectionQueryHandler(collectionName string, persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		return runCollectionQuery(ctx, msg, collectionName, persist)
	}
}

// ensureQueryPagination applies the shared read defaults every collection
// query runs under: default offset pagination (limit 100, totals included),
// IncludeTotal forced on, and the S-17 server-side limit clamp. Single
// source of truth for both the generic query path and projection paths
// like user:query.
func ensureQueryPagination(q *query.Query) *query.Query {
	if q == nil {
		built := query.NewQueryBuilder().Build()
		q = &built
	}
	if q.Pagination == nil {
		includeTotal := true
		q.Pagination = &query.PaginationOptions{
			Type:         query.PaginationTypeOffset,
			Limit:        100,
			IncludeTotal: &includeTotal,
		}
	} else if q.Pagination.IncludeTotal == nil || !*q.Pagination.IncludeTotal {
		includeTotal := true
		q.Pagination.IncludeTotal = &includeTotal
	}
	// S-17: a client-supplied pagination.limit used to pass through
	// untouched — limit: 1000000000 materializes the whole collection.
	// Clamp to a server-side maximum; clients page instead.
	const maxQueryLimit = 1000
	if q.Pagination.Limit > maxQueryLimit {
		q.Pagination.Limit = maxQueryLimit
	}
	return q
}

// NewUsersQueryHandler runs a QDSL query against the _user_ collection and
// returns rows projected through the UserPublic shape, so bcrypt password
// hashes never leave the server on a query path. Row materialization is
// delegated to the generated users model (ReadAs) — this handler owns only
// routing and the page envelope, never binding. It costs one raw read for
// the pagination envelope plus the model read for rows; acceptable on this
// root-gated endpoint. Internal readers use the separate internal
// _user_:read message instead.
func NewUsersQueryHandler(persist persistence.Persistence, logger *zap.Logger) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		users, err := usersmodel.InitSystemUsersModel(persist, logger)
		if err != nil {
			return nil, wrapErr(err, "USER_MODEL_INIT", "failed to initialize users model")
		}

		var q *query.Query
		if raw := msg.Input().GetOr("payload", nil); raw != nil {
			parsed, err := parseCollectionQuery(raw)
			if err != nil {
				return nil, fmt.Errorf("parse query: %w", err)
			}
			q = parsed
		}
		q = ensureQueryPagination(q)

		rows, err := users.ReadAs[*usersmodel.UserPublic](ctx, q)
		if err != nil {
			return nil, wrapErr(err, "USER_QUERY", "failed to query users")
		}
		col, err := persist.Collection(ctx, usersmodel.SystemUsersCollectionName)
		if err != nil {
			return nil, wrapErr(err, "USER_QUERY", "failed to access users collection")
		}
		rctx := common.ContextWithCollectionName(ctx, usersmodel.SystemUsersCollectionName)
		result, err := col.Read(rctx, q)
		if err != nil {
			return nil, wrapErr(err, "USER_QUERY", "failed to query users")
		}

		docs := make([]*document.Document, 0, len(rows))
		for _, r := range rows {
			d, err := r.Document()
			if err != nil {
				return nil, wrapErr(err, "USER_QUERY", "failed to materialize user document")
			}
			docs = append(docs, d)
		}
		return &abstract.Result{
			Page: &abstract.Page{
				Documents:  docs,
				Pagination: result.PaginationInfo,
			},
		}, nil
	}
}

// @note #collections-20270102-003 issue : QDSL joins bypass collection authorization boundaries
// @priority high
// @tags #security #auth #qdsl
//
// Query authorization only checks the outer message and target collection.
// A payload's joins can target arbitrary collections, including system
// collections and collections the caller is not authorized to query directly,
// and the joined fields are returned without a per-target policy check. Joins
// can also be used to filter/sort on data from those unauthorized targets.
// This is currently mitigated only while collection queries remain root-only;
// opening queries to scoped callers or reusing QDSL execution in module
// handlers requires authorizing every join target, rejecting system
// collections, and applying row/field scoping per target.
func NewCollectionQueryHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)
		if IsSystemCollection(name) {
			return nil, common.NewSystemError("SYSTEM_COLLECTION", fmt.Sprintf("collection %q is reserved for system use; query it through its dedicated messages", name))
		}
		return runCollectionQuery(ctx, msg, name, persist)
	}
}

func runCollectionQuery(ctx context.Context, msg abstract.Message, name string, persist persistence.Persistence) (*abstract.Result, error) {
	doc := msg.Input()

	var q *query.Query
	if raw := doc.GetOr("payload", nil); raw != nil {
		parsed, err := parseCollectionQuery(raw)
		if err != nil {
			return nil, fmt.Errorf("parse query: %w", err)
		}
		q = parsed
	}
	q = ensureQueryPagination(q)

	col, err := persist.Collection(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("access collection %q: %w", name, err)
	}

	rctx := common.ContextWithCollectionName(ctx, name)
	result, err := col.Read(rctx, q)
	if err != nil {
		return nil, fmt.Errorf("query collection %q: %w", name, err)
	}

	// @note #collections-20270102-002 issue : Join query rows are returned flat and unnormalized
	// @priority medium
	// @tags #qdsl #joins #response-shape
	//
	// A QDSL join returns flat, table-prefixed fields (for example
	// "AcademicApplicant.firstName" and "AcademicIntake.code") instead of the
	// normal document shape with top-level fields, _id_, and _metadata_.
	// Clients must denormalize every row before feeding it to HestiaCollection
	// proxied documents or DataTable rows, so join responses are not drop-in
	// compatible with the rest of the collection read surface.
	docs := make([]*document.Document, 0, len(result.Data))
	for _, d := range result.Data {
		doc, ok := d.(*document.Document)
		if !ok {
			return nil, fmt.Errorf("persistence returned %T, want *document.Document", d)
		}
		docs = append(docs, doc)
	}
	return &abstract.Result{
		Page: &abstract.Page{
			Documents:  docs,
			Pagination: result.PaginationInfo,
		},
	}, nil
}

func NewReadCollectionHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("name", "").(string)

		var q *query.Query
		if raw := doc.GetOr("query", nil); raw != nil {
			parsed, err := parseCollectionQuery(raw)
			if err != nil {
				return nil, fmt.Errorf("parse query: %w", err)
			}
			q = parsed
		}
		if q == nil {
			built := query.NewQueryBuilder().Build()
			q = &built
		}
		if q.Pagination == nil {
			includeTotal := true
			q.Pagination = &query.PaginationOptions{
				Type:         query.PaginationTypeOffset,
				Limit:        100,
				IncludeTotal: &includeTotal,
			}
		} else if q.Pagination.IncludeTotal == nil || !*q.Pagination.IncludeTotal {
			includeTotal := true
			q.Pagination.IncludeTotal = &includeTotal
		}

		col, err := persist.Collection(ctx, name)
		if err != nil {
			return nil, err
		}
		result, err := col.Read(ctx, q)
		if err != nil {
			return nil, err
		}
		docs := make([]*document.Document, 0, len(result.Data))
		for _, d := range result.Data {
			doc, ok := d.(*document.Document)
			if !ok {
				return nil, fmt.Errorf("persistence returned %T, want *document.Document", d)
			}
			docs = append(docs, doc)
		}
		return &abstract.Result{
			Page: &abstract.Page{
				Documents:  docs,
				Pagination: result.PaginationInfo,
			},
		}, nil
	}
}

func NewDocumentGetHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)
		documentID, _ := doc.GetOr("arguments.doc_id", "").(string)

		if IsSystemCollection(name) {
			return nil, common.NewSystemError("SYSTEM_COLLECTION", fmt.Sprintf("collection %q is reserved for system use; query it through its dedicated messages", name))
		}

		col, err := persist.Collection(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("access collection %q: %w", name, err)
		}

		built := query.NewQueryBuilder().Where(data.DocumentIDField).Eq(documentID).Build()
		result, err := col.Read(ctx, &built)
		if err != nil {
			return nil, fmt.Errorf("get document %q from %q: %w", documentID, name, err)
		}

		if result.Count == 0 {
			return &abstract.Result{}, nil
		}

		r, ok := result.Data[0].(*document.Document)
		if !ok {
			return nil, fmt.Errorf("persistence returned %T, want *document.Document", result.Data[0])
		}
		return &abstract.Result{Document: r}, nil
	}
}
