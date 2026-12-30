package collections

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	persistence "github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/query"
	"github.com/asaidimu/go-anansi/v8/core/schema"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"
	"github.com/asaidimu/go-anansi/v8/core/schema/meta"
	"github.com/asaidimu/go-anansi/v8/core/utils"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

func wrapErr(err error, code, msg string) *common.SystemError {
	if sysErr, ok := errors.AsType[*common.SystemError](err); ok {
		return common.NewSystemError(code, fmt.Sprintf("%s: %s", msg, sysErr.Error())).
			WithCause(sysErr)
	}
	return common.NewSystemError(code, fmt.Sprintf("%s: %s", msg, err.Error()))
}

func NewCollectionCreateHandler(persist persistence.Persistence, policyOp abstract.BindingPolicyStore, registry abstract.Registry, logger *zap.Logger) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		bodyRaw := doc.GetOr("payload", nil)
		var schemaBytes []byte
		if bodyRaw != nil {
			schemaBytes, _ = json.Marshal(bodyRaw)
		}

		// @note #err-20261103-6 issue : Collections are not "schema-less", docs say otherwise
		// @status resolved
		// @priority low
		// @tags #docs #collections
		// @created 2026-11-03
		// @author ai-code-reviewer
		//
		// Resolved: README wording updated to "dynamic schema-declared
		// collections" (runtime-registered schemas). Collection creation still
		// requires a valid Anansi schema; "schema-less" was misleading.
		if len(schemaBytes) == 0 {
			return nil, common.NewSystemError("SCHEMA_REQUIRED", "request body must be a valid Anansi schema definition")
		}

		s, err := definition.FromJSON(schemaBytes)
		if err != nil {
			return nil, wrapErr(err, "PARSE_SCHEMA", "invalid schema JSON")
		}

		name := s.Name
		if name == "" {
			return nil, common.NewSystemError("SCHEMA_MISSING_NAME", "schema must have a 'name' field")
		}

		exists, err := persist.HasCollection(ctx, name)
		if err != nil {
			return nil, wrapErr(err, "COLLECTION_CHECK_FAILED", fmt.Sprintf("failed to check if collection %q exists", name))
		}

		if exists {
			return nil, common.NewSystemError("COLLECTION_EXISTS", fmt.Sprintf("collection %q already exists", name))
		}

		if IsSystemCollection(name) {
			return nil, common.NewSystemError("RESERVED_NAME", fmt.Sprintf("collection name %q is reserved for system use", name))
		}

		meta.NormalizeSchema(s)
		if issues, err := schema.ValidateSchema(s); err != nil || len(issues) > 0 {
			return nil, common.NewSystemError("INVALID_SCHEMA").WithIssues(issues)
		}

		created, err := persist.CreateCollection(ctx, s)
		if err != nil {
			return nil, wrapErr(err, "CREATE_COLLECTION", fmt.Sprintf("failed to create collection %q", name))
		}

		type opDef struct {
			suffix, ruleKey string
		}
		ops := []opDef{
			{"read", "authenticated"},
			{"write", "authenticated"},
			{"delete", "authenticated"},
			{"document:read", "authenticated"},
			{"document:create", "root"},
			{"document:update", "root"},
			{"document:delete", "root"},
		}
		for _, op := range ops {
			opName := "system:collections:" + name + ":" + op.suffix
			if err := policyOp.EnsureBinding(ctx, opName, op.ruleKey); err != nil {
				return nil, wrapErr(err, "ENSURE_OPERATION", fmt.Sprintf("register operation %s", opName))
			}
		}

		if err := policyOp.ReloadPolicies(ctx); err != nil {
			logger.Warn("Policy reload after collection create failed", zap.String("collection", name), zap.Error(err))
		}

		if err := RegisterDocumentHandlers(registry, persist, name); err != nil {
			return nil, wrapErr(err, "REGISTER_DOCUMENT_HANDLERS", fmt.Sprintf("register document handlers for collection %q", name))
		}

		metadata := created.Metadata(context.Background(), nil, false)
		now := time.Now().UTC().Format(time.RFC3339)
		return dispatch.NewDocumentResultFrom(&CollectionMetaView{
			Name:    name,
			Schema:  metadata.Schema.AsMap(),
			Created: now,
			Updated: now,
		})
	}
}

func NewCollectionDeleteHandler(persist persistence.Persistence, policyOp abstract.BindingPolicyStore, registry abstract.Registry, logger *zap.Logger) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)

		if IsSystemCollection(name) {
			return nil, fmt.Errorf("collection %q is a system collection and cannot be deleted", name)
		}

		docSuffixes := []string{"document:create", "document:read", "document:update", "document:delete"}
		for _, s := range docSuffixes {
			registry.DeleteHandler("system:collections:" + name + ":" + s)
		}

		if _, err := persist.Delete(ctx, name); err != nil {
			return nil, fmt.Errorf("delete collection %q: %w", name, err)
		}

		suffixes := []string{"read", "write", "delete", "document:create", "document:read", "document:update", "document:delete"}
		for _, s := range suffixes {
			opName := "system:collections:" + name + ":" + s
			if err := policyOp.DeleteBinding(ctx, opName); err != nil {
				logger.Warn("Failed to delete operation", zap.String("operation", opName), zap.Error(err))
			}
		}

		if err := policyOp.ReloadPolicies(ctx); err != nil {
			logger.Warn("Policy reload after collection delete failed", zap.String("collection", name), zap.Error(err))
		}

		return dispatch.NewDocumentResultFrom(&CollectionDeletedView{Name: name})
	}
}

var iamProtectedCollections = map[string]struct{}{
	"_iam_rule_":         {},
	"_operation_policy_": {},
}

func isIAMProtectedCollection(name string) bool {
	_, ok := iamProtectedCollections[name]
	return ok
}

func NewDocumentCreateHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {

// @note #xsq85p issue : Redundant work
// @status resolved
// @priority medium
// Resolved: create handler now uses collection schema-bound pool.FromMap(body) directly (no JSON marshal round-trip). Verified collections tests pass.
//
// Resolved: document creation now builds via the collection schema-bound pool
// (pool.FromMap) and does not marshal the body map back to JSON. The handler
// consumes the decoded payload map directly.

		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)

		if IsSystemCollection(name) {
			return nil, common.NewSystemError("SYSTEM_COLLECTION", fmt.Sprintf("collection %q is reserved for system use", name))
		}

		if isIAMProtectedCollection(name) {
			return nil, common.NewSystemError("PROTECTED_COLLECTION", fmt.Sprintf("direct writes to %q are not allowed; use the dedicated policy API", name))
		}

		bodyRaw := doc.GetOr("payload", nil)

		var body map[string]any
		if bodyRaw != nil {
			body, _ = bodyRaw.(map[string]any)
		}
		if len(body) == 0 {
			return nil, common.NewSystemError("DOCUMENT_REQUIRED", "request body must be a valid JSON document")
		}

		col, err := persist.Collection(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("access collection %q: %w", name, err)
		}

		// Build the document through the collection's schema-bound pool rather
		// than schema-free data.MustNewDocument. The pool coerces JSON values
		// into their declared field types as it writes each slot (a JSON integer
		// arrives as float64 from a binding or HTTP body, for example), so direct
		// and HTTP callers validate identically. No marshal round-trip is needed.
		pool, err := col.DocumentPool(ctx)
		if err != nil {
			return nil, fmt.Errorf("resolve document pool for %q: %w", name, err)
		}
		createdDoc, err := pool.FromMap(body)
		if err != nil {
			return nil, fmt.Errorf("decode document for %q: %w", name, err)
		}

		created, err := col.CreateOne(ctx, createdDoc)
		if err != nil {
			return nil, fmt.Errorf("create document in %q: %w", name, err)
		}

		r, ok := created.Data.(*document.Document)
		if !ok {
			return nil, fmt.Errorf("persistence returned %T, want *document.Document", created.Data)
		}
		return &abstract.Result{Document: r}, nil
	}
}

func NewDocumentDeleteHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)

		if IsSystemCollection(name) {
			return nil, common.NewSystemError("SYSTEM_COLLECTION", fmt.Sprintf("collection %q is reserved for system use", name))
		}

		if isIAMProtectedCollection(name) {
			return nil, common.NewSystemError("PROTECTED_COLLECTION", fmt.Sprintf("direct writes to %q are not allowed; use the dedicated policy API", name))
		}

		documentID, _ := doc.GetOr("arguments.doc_id", "").(string)

		col, err := persist.Collection(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("access collection %q: %w", name, err)
		}

		filter := query.NewQueryBuilder().Where(data.DocumentIDField).Eq(documentID).Build().Filters
		deleted, err := col.Delete(ctx, filter, false)
		if err != nil {
			return nil, fmt.Errorf("delete document %q from %q: %w", documentID, name, err)
		}
		if deleted == 0 {
			return nil, fmt.Errorf("document %q not found in %q", documentID, name)
		}

		return &abstract.Result{}, nil
	}
}

func NewDocumentUpdateHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)

		if IsSystemCollection(name) {
			return nil, common.NewSystemError("SYSTEM_COLLECTION", fmt.Sprintf("collection %q is reserved for system use", name))
		}

		if isIAMProtectedCollection(name) {
			return nil, common.NewSystemError("PROTECTED_COLLECTION", fmt.Sprintf("direct writes to %q are not allowed; use the dedicated policy API", name))
		}

		documentID, _ := doc.GetOr("arguments.doc_id", "").(string)
		if documentID == "" {
			return nil, common.NewSystemError("UPDATE_TARGET_REQUIRED", "arguments.doc_id is required; use document:update_many with a { set, filter } envelope to update by filter")
		}
		bodyRaw := doc.GetOr("payload", nil)

		var body map[string]any
		if bodyRaw != nil {
			body, _ = bodyRaw.(map[string]any)
		}
		if len(body) == 0 {
			return nil, common.NewSystemError("DOCUMENT_REQUIRED", "request body must be a valid JSON document")
		}

		return applyDocumentUpdate(ctx, persist, name, documentID, body)
	}
}

// NewDocumentUpdateManyHandler updates every document matching a filter. The
// payload is a { set, filter } envelope and no doc_id is accepted — this is
// what makes the message routable (document:update embeds /{doc_id}).
func NewDocumentUpdateManyHandler(persist persistence.Persistence) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		doc := msg.Input()
		name, _ := doc.GetOr("arguments.name", "").(string)

		if IsSystemCollection(name) {
			return nil, common.NewSystemError("SYSTEM_COLLECTION", fmt.Sprintf("collection %q is reserved for system use", name))
		}

		if isIAMProtectedCollection(name) {
			return nil, common.NewSystemError("PROTECTED_COLLECTION", fmt.Sprintf("direct writes to %q are not allowed; use the dedicated policy API", name))
		}

		bodyRaw := doc.GetOr("payload", nil)
		var body map[string]any
		if bodyRaw != nil {
			body, _ = bodyRaw.(map[string]any)
		}
		if len(body) == 0 {
			return nil, common.NewSystemError("DOCUMENT_REQUIRED", "request body must be a { set, filter } envelope")
		}

		return applyDocumentUpdate(ctx, persist, name, "", body)
	}
}

// applyDocumentUpdate runs a document update against name. With a non-empty
// documentID the body is a raw partial (legacy by-id path); with an empty
// documentID the body must be a { set, filter } envelope (exactly one
// targeting mode — never both, never neither).
func applyDocumentUpdate(ctx context.Context, persist persistence.Persistence, name, documentID string, body map[string]any) (*abstract.Result, error) {
	col, err := persist.Collection(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("access collection %q: %w", name, err)
	}

	var filter *query.QueryFilter
	setBody := body
	if documentID == "" {
		// Filter-targeted update: the payload is a { set, filter } envelope.
		setFrag, _ := body["set"].(map[string]any)
		filterFrag := body["filter"]
		if len(setFrag) == 0 || filterFrag == nil {
			return nil, common.NewSystemError("UPDATE_TARGET_REQUIRED", "update requires exactly one of arguments.doc_id or a payload { set, filter } envelope")
		}
		filterBytes, err := json.Marshal(filterFrag)
		if err != nil || len(filterBytes) == 0 {
			return nil, common.NewSystemError("UPDATE_FILTER_INVALID", "update filter must be a valid JSON query filter")
		}
		var qf query.QueryFilter
		if err := json.Unmarshal(filterBytes, &qf); err != nil {
			return nil, common.NewSystemError("UPDATE_FILTER_INVALID", fmt.Sprintf("invalid update filter: %s", err.Error())).WithCause(err)
		}
		filter = &qf
		setBody = setFrag
	} else {
		filter = query.NewQueryBuilder().Where(data.DocumentIDField).Eq(documentID).Build().Filters
	}

	// Build the patch through the collection's schema-bound pool so values are
	// coerced to their declared types (JSON numbers arrive as float64).
	pool, err := col.DocumentPool(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve document pool for %q: %w", name, err)
	}
	setDoc, err := pool.Patch()
	if err != nil {
		return nil, fmt.Errorf("create update patch for %q: %w", name, err)
	}
	for key, value := range setBody {
		if err := setDoc.Set(key, value); err != nil {
			return nil, common.NewSystemError("DOCUMENT_INVALID", fmt.Sprintf("invalid update field %q", key)).WithCause(err)
		}
	}

	result, err := col.Update(ctx, &persistence.CollectionUpdate{
		Set:            setDoc,
		Filter:         filter,
		ReturnDocument: utils.PrimitivePtr(true),
	})
	if err != nil {
		return nil, fmt.Errorf("update documents in %q: %w", name, err)
	}

	if len(result.Data) == 0 {
		return nil, common.NewSystemError("DOCUMENT_NOT_FOUND", fmt.Sprintf("no documents matched the update target in %q", name))
	}

	r, ok := result.Data[0].(*document.Document)
	if !ok {
		return nil, fmt.Errorf("persistence returned %T, want *document.Document", result.Data[0])
	}
	return &abstract.Result{Document: r}, nil
}

func RegisterDocumentHandlers(r abstract.Registry, persist persistence.Persistence, name string) error {
	createHandler := NewDocumentCreateHandler(persist)
	getHandler := NewDocumentGetHandler(persist)
	updateHandler := NewDocumentUpdateHandler(persist)
	deleteHandler := NewDocumentDeleteHandler(persist)

	docCmdInfo := abstract.HandlerInfo{Description: fmt.Sprintf("Create a document in %q", name), Enabled: true}
	docQryInfo := abstract.HandlerInfo{Description: fmt.Sprintf("Get a document from %q", name), Enabled: true}
	docUpdInfo := abstract.HandlerInfo{Description: fmt.Sprintf("Update a document in %q", name), Enabled: true}
	docDelInfo := abstract.HandlerInfo{Description: fmt.Sprintf("Delete a document from %q", name), Enabled: true}

	if err := r.RegisterHandler("system:collections:"+name+":document:create", createHandler, docCmdInfo); err != nil {
		return err
	}
	if err := r.RegisterHandler("system:collections:"+name+":document:read", getHandler, docQryInfo); err != nil {
		return err
	}
	if err := r.RegisterHandler("system:collections:"+name+":document:update", updateHandler, docUpdInfo); err != nil {
		return err
	}
	if err := r.RegisterHandler("system:collections:"+name+":document:delete", deleteHandler, docDelInfo); err != nil {
		return err
	}

	return nil
}
