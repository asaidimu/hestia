// @note #org-20260821-001 todo : Split module.go into focused files
// @status open
// @priority medium
// @tags #organization #refactor
//
// module.go currently contains 4 unrelated concerns in 175 lines:
// - Input, ArgumentDefinition (message input schema)
// - Module interface (lifecycle)
// - Capability, MessageRegistration (message registration)
//
// A human looking for Input would guess input.go, not module.go.
// This hurts discoverability and increases modification risk.
//
// Resolution:
// 1. Create input.go with Input, ArgumentDefinition, and their methods
// 2. Keep module.go with Module interface only
// 3. Create registration.go with Capability and MessageRegistration
//
// Files affected:
// - core/abstract/module.go (split into 3 files)
// - All files importing these types (no code changes needed, just file moves)
package abstract

import (
	"context"
	"sort"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"
)

type ArgumentDefinition struct {
	Name string
	Type definition.FieldType
	// CatchAll marks a trailing path argument that greedily consumes all
	// remaining path segments (e.g. a blob key containing slashes).
	// DeriveRoute renders it as {Name*}; transports must not encode the
	// embedded slashes when substituting it.
	CatchAll bool
}

// @note #review-20260821-020 issue : Abstraction leak in Input struct
// @status resolved
// @priority high
// @tags #review #design
// The Input struct contained a HeaderFields map (an HTTP header → field
// binding) flagged "THIS IS AN ABSTRACTION LEAK". It has been removed:
// transport-context fields are now declared in the input schema itself under
// a "context" root section (`input:"context.session_id"` tags); the HTTP
// interface lifts matching headers into them deterministically. The
// deprecated Arguments/Modifiers/Payload fields have been removed too —
// Arguments(), Modifiers() and Payload() always derived from the schema.
// Resolved in two steps. (1) HeaderFields — the flagged abstraction leak — was removed: transport-context bindings are declared by the input schema itself under a context root section (input:"context.session_id" tags); the HTTP interface derives header names deterministically (standard spelling first, then X-prefixed custom form, case-insensitive) and lifts them into the document's context section. The header_fields annotation attribute is removed and now fails codegen loudly. (2) The deprecated Arguments/Modifiers/Payload fields are deleted; Args(), Mods() and PayloadType() always derived from the schema, so the only production caller on the raw field (wails DeriveRoute) moved to Args(). Input is now just Schema + ResourceIDField. Streaming (2026-08-31) re-added one orthogonal flag: Streaming marks operations whose input arrives as a document stream (NDJSON body), independent of Verb — a bulk import is Create + Streaming.
type Input struct {
	Schema          *definition.Schema
	ResourceIDField string
	// Streaming marks the operation as taking a streamed request body: the
	// transport frames the body as NDJSON and feeds one document per item
	// into Message.InputChannel(). Orthogonal to Verb — Verb still drives
	// the HTTP method (a streaming bulk import registers as Create → POST).
	Streaming bool
	// CatchAll names the trailing path argument (if any) that greedily
	// consumes all remaining path segments, e.g. a blob key containing
	// slashes. Declared via catchall="key" in @hestia.register.
	// Arguments() marks the matching definition; DeriveRoute renders it
	// as {Name*}.
	CatchAll string
}

// Arguments extracts argument definitions by looking up the "arguments" field
// in the primary schema, resolving its referenced nested schema, and returning
// its sub-fields sorted by FieldId (UUIDv7) to preserve order.
func (i Input) Arguments() []ArgumentDefinition {
	if i.Schema == nil {
		return nil
	}

	// 1. Locate the top-level "arguments" field
	_, field := i.Schema.FindField("arguments")
	if field == nil || field.Schema.IsZero() {
		return nil
	}

	// 2. Extract the schema reference payload
	ref, ok := field.Schema.Value().(definition.SchemaReference)
	if !ok {
		return nil
	}

	// 3. Resolve the nested schema from the primary schema registry
	nestedSchema, exists := i.Schema.Schemas[ref.ID]
	if !exists {
		return nil
	}

	// 4. Collect field IDs and sort them to preserve deterministic order
	ids := make([]definition.FieldId, 0, len(nestedSchema.Fields))
	for id := range nestedSchema.Fields {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(a, b int) bool {
		return ids[a] < ids[b]
	})

	// 5. Map the sorted fields into []ArgumentDefinition
	args := make([]ArgumentDefinition, 0, len(ids))
	for _, id := range ids {
		f := nestedSchema.Fields[id]
		args = append(args, ArgumentDefinition{
			Name:     string(f.Name),
			Type:     f.Type,
			CatchAll: i.CatchAll != "" && string(f.Name) == i.CatchAll,
		})
	}

	return args
}

// ContextFields returns the declared transport-context field names: the
// sub-fields of the schema's "context" root section, in deterministic
// FieldId order. Transports lift these from request metadata (HTTP headers)
// into the document's context section before dispatch.
func (i Input) ContextFields() []string {
	if i.Schema == nil {
		return nil
	}

	_, field := i.Schema.FindField("context")
	if field == nil || field.Schema.IsZero() {
		return nil
	}

	ref, ok := field.Schema.Value().(definition.SchemaReference)
	if !ok {
		return nil
	}

	nestedSchema, exists := i.Schema.Schemas[ref.ID]
	if !exists {
		return nil
	}

	ids := make([]definition.FieldId, 0, len(nestedSchema.Fields))
	for id := range nestedSchema.Fields {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })

	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, string(nestedSchema.Fields[id].Name))
	}
	return names
}

// Modifiers returns the field type definitions for modifiers if present.
func (i Input) Modifiers() map[string]definition.FieldType {
	if i.Schema == nil {
		return nil
	}

	_, field := i.Schema.FindField("modifiers")
	if field == nil || field.Schema.IsZero() {
		return nil
	}

	ref, ok := field.Schema.Value().(definition.SchemaReference)
	if !ok {
		return nil
	}

	nestedSchema, exists := i.Schema.Schemas[ref.ID]
	if !exists {
		return nil
	}

	mods := make(map[string]definition.FieldType, len(nestedSchema.Fields))
	for _, f := range nestedSchema.Fields {
		mods[string(f.Name)] = f.Type
	}

	return mods
}

// Payload retrieves the FieldType of the "payload" field in the schema.
func (i Input) Payload() definition.FieldType {
	if i.Schema == nil {
		return definition.FieldTypeUnknown
	}

	_, field := i.Schema.FindField("payload")
	if field == nil {
		return definition.FieldTypeUnknown
	}

	return field.Type
}

type Module interface {
	Name() string

	// Migrate applies the module's schema migrations to persistence before
	// Setup runs. Modules with no migrations may leave this as a no-op
	// (BaseModule provides one).
	Migrate(ctx context.Context, p base.Persistence) error

	// Setup registers the module's service providers into the shared runtime
	// container rt. Boot pre-populates rt with base providers (persistence,
	// logger, dispatcher) before any module runs; modules resolve them via
	// abstract.MustResolve[T](rt). In the two-phase boot, Setup only registers
	// providers; the container is sealed with Rebuild after all modules run.
	Setup(ctx context.Context, rt Container) error

	// Capabilities is called after all modules have been set up and the shared
	// runtime container has been rebuilt. It resolves the module's services
	// from rt and returns the message registrations they expose.
	Capabilities(rt Container) ([]Capability, error)

	// Dependencies returns the names of modules that must be set up
	// before this one. Used for topological ordering of module init.
	Dependencies() []string

	// Start is called after all modules are set up, in dependency order.
	Start(ctx context.Context) error

	// Stop is called on graceful shutdown, in reverse dependency order.
	Stop(ctx context.Context) error

	// Health returns module-specific health data. Nil means healthy
	// with no additional detail. An error signals degraded health.
	Health(ctx context.Context) any
}

type Capability struct {
	Name     string
	Messages []MessageRegistration
}

// MessageResultKind describes the wire response shape an operation produces.
// It is explicit metadata because the concrete handler result (not the
// introspection schema alone) determines the HTTP response body. Hand-written
// registrations may leave it empty; consumers treat the zero value as unknown
// for backwards compatibility.
type MessageResultKind string

const (
	MessageResultEmpty     MessageResultKind = "empty"
	MessageResultDocument  MessageResultKind = "document"
	MessageResultDocuments MessageResultKind = "documents"
	MessageResultPage      MessageResultKind = "page"
	MessageResultBlob      MessageResultKind = "blob"
	MessageResultStream    MessageResultKind = "stream"
	MessageResultRaw       MessageResultKind = "raw"
	MessageResultUnknown   MessageResultKind = "unknown"
)

// Normalized returns the declared result kind, or unknown when unset or not a
// recognized value.
func (k MessageResultKind) Normalized() MessageResultKind {
	switch k {
	case MessageResultEmpty, MessageResultDocument, MessageResultDocuments,
		MessageResultPage, MessageResultBlob, MessageResultStream,
		MessageResultRaw, MessageResultUnknown:
		return k
	default:
		return MessageResultUnknown
	}
}

type MessageRegistration struct {
	Name          string         `json:"name"`
	Handler       MessageHandler `json:"-"`
	Description   string         `json:"description"`
	Intent        Verb           `json:"intent"`
	Enabled       bool           `json:"enabled"`
	BootstrapSafe bool           `json:"bootstrap_safe"`
	Internal      bool           `json:"internal"`
	// FireAndForget tells transports to accept the message and respond
	// immediately without waiting for handler completion. HTTP answers 202
	// Accepted with the message ID; validation and synchronous chain
	// rejections (auth, rate limit) still fail the request normally.
	// Until durable execution lands, accepted work is best-effort: if the
	// process dies after the ack, the handler never runs and the caller is
	// not notified. HTTP-only today; other transports await regardless.
	FireAndForget bool `json:"fire_and_forget,omitempty"`
	// ResultKind is the wire response shape of the handler (see
	// MessageResultKind). Generated registrations populate it from the
	// service annotation; empty means unknown for hand-written entries.
	ResultKind MessageResultKind  `json:"result_kind,omitempty"`
	Input      Input              `json:"input,omitempty"`
	Output     *definition.Schema `json:"output,omitempty"`
}
