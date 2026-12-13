package runtime

import (
        "context"
        "strings"

        "github.com/asaidimu/go-anansi/v8/core/common"
        "github.com/asaidimu/go-anansi/v8/core/document"

        "github.com/asaidimu/hestia/core/abstract"
)

// SanitizationDispatcher sets the sanitization scope on ingoing messages
// and sanitizes outgoing documents. The scope is derived from the feature
// name (second segment of the message name: "system:users:user:get" → "users").
type SanitizationDispatcher struct {
        next abstract.Dispatcher
}

// ResultSanitizationScopeMetaKey is the result-metadata key under which the
// dispatcher stashes the message's sanitization scope for STREAMED results.
// The SSE transport applies it per document while draining (see
// serializeStreamResult): an interposed sanitizer goroutine here would block
// forever once the writer stops consuming, because fasthttp's RequestCtx.Done()
// never fires on client disconnect and stream teardown is writer-owned (S-19).
const ResultSanitizationScopeMetaKey = "hestia.sanitization.result_scope"

// StreamSanitizeArgs resolves the sanitization scope stashed on a streamed
// result (see sanitizeResult for why the scope is stashed rather than applied
// inline) and re-materializes it as a context suitable for per-document
// Sanitize calls. The metadata key is consumed so it never leaks into
// response metadata. Returns nil when no scope was stashed.
func StreamSanitizeArgs(ctx context.Context, res *abstract.Result) []context.Context {
        if res.Metadata == nil {
                return nil
        }
        scopes, ok := res.Metadata[ResultSanitizationScopeMetaKey].([]string)
        delete(res.Metadata, ResultSanitizationScopeMetaKey)
        if !ok || len(scopes) == 0 {
                return nil
        }
        sctx := ctx
        for _, s := range scopes {
                sctx = common.ContextWithSanitizationScope(sctx, s)
        }
        return []context.Context{sctx}
}

func NewSanitizationDispatcher(next abstract.Dispatcher) *SanitizationDispatcher {
        return &SanitizationDispatcher{next: next}
}

func (d *SanitizationDispatcher) Wrap(next abstract.Dispatcher) abstract.Dispatcher {
        return &SanitizationDispatcher{next: next}
}

func (d *SanitizationDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
        scope := featureScope(msg.Name())

        // Set scope on message context so downstream handlers/dispatchers see it.
        // sanitizeCtx is the context sanitization runs against: the completion
        // callback's ctx is the caller's ctx, which does NOT carry the message's
        // scope, so the scoped message context is captured here instead.
        sanitizeCtx := ctx
        enrichedMsg := msg
        if scope != "" {
                tctx := common.ContextWithSanitizationScope(msg.Context(), scope)
                enrichedMsg = &sanitizationMessage{Message: msg, ctx: tctx}
                sanitizeCtx = tctx
        }

        return d.next.Send(ctx, enrichedMsg, func(cctx context.Context, res *abstract.Result, handlerErr error) {
                if res != nil && handlerErr == nil {
                        sanitizeResult(res, sanitizeCtx)
                }
                onComplete(cctx, res, handlerErr)
        })
}

// featureScope extracts the feature name from a message name.
// "system:users:user:get" → "users", "system:apikeys:key:create" → "apikeys".
func featureScope(msgName string) string {
        parts := strings.SplitN(msgName, ":", 3)
        if len(parts) >= 2 {
                return parts[1]
        }
        return ""
}

// @note #perf-20261129-002 issue : Result documents are sanitized and cloned twice
// @status resolved
// @see #perf-20261129-003
// @see #perf-20261129-004
// @priority high
//
// This dispatcher replaces res.Document with a Sanitize() clone, then the
// HTTP serializer calls Sanitize() again in serializeOutputField. In anansi
// v8.10.3 Sanitize() deep-copies even when no sanitizer applies, and
// Result.Release() only releases the clone currently stored in res.Document.
// The original result document and the HTTP clone are never returned to the
// pool. Sanitize once and transfer ownership explicitly.
//
// Resolved 2026-12-13: the dispatcher is now the single sanitize point and
// returns each superseded original to its pool as soon as the sanitized clone
// replaces it. Transports serialize the clone already stored in the result;
// the HTTP serializer transfers that clone's ownership to the response so it
// is released after the body is written (see serializeOutputField).

// sanitizeResult sanitizes all documents in a result using the context's scope.
func sanitizeResult(res *abstract.Result, ctx context.Context) {
        if res.Document != nil {
                if sane := sanitizeDocument(res.Document, ctx); sane != nil {
                        res.Document = sane
                }
        }
        if res.Documents != nil {
                res.Documents = sanitizeDocuments(res.Documents, ctx)
        }
        if res.Page != nil && res.Page.Documents != nil {
                res.Page.Documents = sanitizeDocuments(res.Page.Documents, ctx)
        }
        // Streamed outputs (DocumentChannel) cannot be wrapped with a sanitizer
        // goroutine here: stream teardown is writer-owned (S-19) and the writer
        // stops consuming without closing the source, so an interposed goroutine
        // would block forever on a send with no receiver. The scope is stashed on
        // the result instead; the transport applies it per document as it drains
        // (serializeStreamResult).
        if res.DocumentChannel != nil {
                if scopes := common.SanitizationScopesFromContext(ctx); len(scopes) > 0 {
                        if res.Metadata == nil {
                                res.Metadata = make(map[string]any)
                        }
                        res.Metadata[ResultSanitizationScopeMetaKey] = scopes
                }
        }
}

// sanitizeDocument returns the sanitized clone for d and releases d once it is
// no longer referenced. On failure it leaves d in place (the caller keeps its
// current permissive fallback) and does not leak a clone.
func sanitizeDocument(d *document.Document, ctx context.Context) *document.Document {
        if d == nil {
                return nil
        }
        sane, err := d.Sanitize(ctx)
        if err != nil || sane == nil {
                return nil
        }
        sd, ok := sane.(*document.Document)
        if !ok {
                // Sanitize returned a non-document Documenter; drop it and keep
                // the original rather than silently changing the result shape.
                return nil
        }
        if sd != d {
                d.Release()
        }
        return sd
}

// sanitizeDocuments replaces every document in docs with its sanitized clone
// and releases the originals. Documents that fail to sanitize are dropped and
// released, matching the previous slice behaviour (which omitted them) without
// leaking their pooled containers.
func sanitizeDocuments(docs []*document.Document, ctx context.Context) []*document.Document {
        sanitized := make([]*document.Document, 0, len(docs))
        for _, d := range docs {
                if d == nil {
                        continue
                }
                if sane := sanitizeDocument(d, ctx); sane != nil {
                        sanitized = append(sanitized, sane)
                } else {
                        // Sanitization failed (or returned a foreign Documenter):
                        // drop the document, matching the previous slice
                        // behaviour, but return its container to the pool.
                        d.Release()
                }
        }
        return sanitized
}

type sanitizationMessage struct {
        abstract.Message
        ctx context.Context
}

func (m *sanitizationMessage) Context() context.Context { return m.ctx }

var _ abstract.Dispatcher = (*SanitizationDispatcher)(nil)
