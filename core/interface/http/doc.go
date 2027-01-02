package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/document"
	cjson "github.com/asaidimu/go-anansi/v8/core/encoding/json"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"

	"github.com/asaidimu/hestia/core/runtime"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

func rootField(s *definition.Schema, name string) bool {
	if s == nil {
		return false
	}
	_, f := s.FindField(name)
	return f != nil
}

// requestHeaderValue returns the first value of the named request header,
// matching case-insensitively. fasthttp canonicalizes header names it
// receives (X-Session-ID → X-Session-Id), while registrations declare them
// in their canonical, human-readable form, so an exact map lookup would
// silently drop headers like X-Session-ID and X-Chunk-SHA256.
func requestHeaderValue(headers map[string][]string, name string) (string, bool) {
	if vals, ok := headers[name]; ok && len(vals) > 0 {
		return vals[0], true
	}
	canonical := http.CanonicalHeaderKey(name)
	if vals, ok := headers[canonical]; ok && len(vals) > 0 {
		return vals[0], true
	}
	for k, vals := range headers {
		if len(vals) > 0 && strings.EqualFold(k, name) {
			return vals[0], true
		}
	}
	return "", false
}

// @note #perf-20260821-004 issue : BuildInputDocument uses unnecessary JSON round-trip
// @status resolved
// @priority critical
// @tags #performance #correctness
// @assignee opencode
// @see #perf-20261129-004
//
// BuildInputDocument manually constructs a JSON string by marshaling each
// field, concatenating into a JSON object, then parsing it back into a
// document via pool.FromJSON. This is:
//
// 1. Wasteful: marshal Go values → JSON bytes → concatenate → parse JSON
// 2. Incorrect for bytes: json.Marshal([]byte) base64-encodes, double-encoding
// 3. Error-prone: manual JSON construction can produce invalid JSON
//
// The anansi Document has direct Set* methods:
//
//	doc, _ := pool.New()
//	doc.SetString("arguments.name", value)
//	doc.SetBytes("payload", req.Body)
//
// This should populate fields directly without JSON:
//  1. pool.New() to get an empty document
//  2. For context: iterate input.ContextFields(), set each from req.Headers
//     via contextHeaderCandidates
//  3. For arguments: iterate input.Arguments(), set each from req.PathParams
//  4. For modifiers: iterate input.Modifiers(), set each from req.Query
//  5. For payload: if bytes, doc.SetBytes(); if JSON, use DecodeJSONField
//
// Note: Do NOT duplicate JSON decode logic. The anansi decoder (go-anansi/
// core/encoding/json) is already optimized. Use DecodeJSONField for JSON
// payloads — it decodes a single field directly into the document without
// building an intermediate JSON object.
//
// Impact:
// - Eliminates marshal/parse round-trip (2x CPU savings)
// - Eliminates base64 encoding for byte payloads (33% memory savings)
// - Eliminates intermediate JSON buffer allocation
// - For IoT/HFT: Critical for reducing per-request latency
//
// Resolution: Rewrite BuildInputDocument to use pool.New() and doc.Set*()
// methods directly, using DecodeJSONField only for JSON payload types.
// Any fix must also replace both FromJSON call sites with the canonical codec
// API; current go-anansi main removes pool.FromJSON entirely.
// Resolved: BuildInputDocument now allocates via pool.New(), writes
// context/arguments/modifiers with doc.Set, stores byte payloads directly
// with doc.Set("payload", req.Body), decodes JSON payloads in place with
// cjson.DecodeJSONField, and refreshes doc.Hash() after population. Required
// input fields are still enforced by validateRequiredFields, which caches a
// strict ContainerValidator and surfaces only REQUIRED_FIELD_MISSING.
// Covered by the doc/streaming/register/wails parity tests.

// contextHeaderCandidates returns the deterministic candidate list for
// lifting a declared context field from request headers, most specific
// standard form first: "content_type" → ["Content-Type", "X-Content-Type"].
// The standard spelling wins when a client supplies both; the X-prefixed
// form covers custom transport headers like X-Session-ID. Matching is done
// case-insensitively by requestHeaderValue.
func contextHeaderCandidates(field string) []string {
	kebab := toKebabTitle(field)
	return []string{kebab, "X-" + kebab}
}

// toKebabTitle converts a snake_case schema field name to canonical HTTP
// header casing: "session_id" → "Session-Id", "sha256" → "Sha256",
// "chunk_sha256" → "Chunk-Sha256".
func toKebabTitle(name string) string {
	parts := strings.Split(name, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "-")
}

// streamEnvelope holds the constant (per-request) sections of an input
// document — context, arguments, modifiers — computed once so streamed items
// only pay for payload substitution. It is the factored-out prefix of
// BuildInputDocument (todo/streaming-codegen.md §B).
type streamEnvelope struct {
	prefix []byte // JSON object fragment, e.g. `"context":{...},"arguments":{...}`; no surrounding braces, empty when no sections present
}

// newStreamEnvelope builds the constant prefix from the request: headers for
// context fields, path params for arguments, query params for modifiers.
func newStreamEnvelope(input runtime.Input, req Request) (*streamEnvelope, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')

	writeSection := func(name string, val []byte) {
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		buf.WriteString(`"`)
		buf.WriteString(name)
		buf.WriteString(`":`)
		buf.Write(val)
	}

	if fields := input.ContextFields(); len(fields) > 0 && rootField(input.Schema, "context") {
		contextVals := make(map[string]any)
		for _, field := range fields {
			for _, candidate := range contextHeaderCandidates(field) {
				if v, ok := requestHeaderValue(req.Headers, candidate); ok {
					contextVals[field] = v
					break
				}
			}
		}
		if len(contextVals) > 0 {
			ctxJSON, err := json.Marshal(contextVals)
			if err != nil {
				return nil, err
			}
			writeSection("context", ctxJSON)
		}
	}

	if rootField(input.Schema, "arguments") {
		args := make(map[string]any)
		for _, argDef := range input.Arguments() {
			if v, ok := req.PathParams[argDef.Name]; ok {
				args[argDef.Name] = v
			}
		}
		if len(args) > 0 {
			argsJSON, err := json.Marshal(args)
			if err != nil {
				return nil, err
			}
			writeSection("arguments", argsJSON)
		}
	}

	if rootField(input.Schema, "modifiers") {
		modifiers := make(map[string]any)
		for name := range input.Modifiers() {
			if vals, ok := req.Query[name]; ok && len(vals) > 0 {
				modifiers[name] = vals[0]
			}
		}
		if len(modifiers) > 0 {
			modifiersJSON, err := json.Marshal(modifiers)
			if err != nil {
				return nil, err
			}
			writeSection("modifiers", modifiersJSON)
		}
	}

	// Close the object, then strip the braces: prefix is the bare fragment
	// between them ("a":1,"b":2), empty when no sections were written.
	buf.WriteByte('}')
	return &streamEnvelope{prefix: buf.Bytes()[1 : buf.Len()-1]}, nil
}

// itemDocument materializes one streamed item: the constant envelope plus the
// item's raw JSON payload, then validates it against the input schema. A
// validation failure (including validator init failure — fail closed per
// S-14) returns an error and releases the document; the producer turns that
// into a StreamItem{Err} and keeps going, leaving the abort decision to the
// handler.
func (e *streamEnvelope) itemDocument(pool *document.DocumentPool, input runtime.Input, payload json.RawMessage) (*document.Document, error) {
	if pool == nil {
		return nil, fmt.Errorf("no input schema: streamed items cannot be materialized")
	}
	if rootField(input.Schema, "payload") && input.Payload() == definition.FieldTypeBytes {
		return nil, fmt.Errorf("bytes payloads cannot be streamed as NDJSON")
	}

	var buf bytes.Buffer
	buf.WriteByte('{')
	buf.Write(e.prefix)
	if buf.Len() > 1 {
		buf.WriteByte(',')
	}
	buf.WriteString(`"payload":`)
	buf.Write(payload)
	buf.WriteByte('}')

	doc, err := pool.New()
	if err != nil {
		return nil, err
	}
	if err := cjson.Unmarshal(buf.Bytes(), doc); err != nil {
		return nil, err
	}
	if issues, ok := dispatch.ValidateInputDocument(input.Schema, doc); !ok {
		doc.Release()
		return nil, validationIssuesError(issues)
	}
	return doc, nil
}

func validationIssuesError(issues []common.Issue) error {
	msgs := make([]string, 0, len(issues))
	for _, issue := range issues {
		msgs = append(msgs, issue.Message)
	}
	return fmt.Errorf("validation failed: %s", strings.Join(msgs, "; "))
}

// applyEnvelope writes the constant request sections into doc: context fields
// lifted from headers, arguments from path parameters, modifiers from query
// parameters. Values are written field by field through the document's typed
// setters, which coerce path/query strings to the schema-declared type.
func applyEnvelope(doc *document.Document, input runtime.Input, req Request) error {
	if fields := input.ContextFields(); len(fields) > 0 && rootField(input.Schema, "context") {
		for _, field := range fields {
			for _, candidate := range contextHeaderCandidates(field) {
				if v, ok := requestHeaderValue(req.Headers, candidate); ok {
					if err := doc.Set("context."+field, v); err != nil {
						return err
					}
					break
				}
			}
		}
	}

	if rootField(input.Schema, "arguments") {
		for _, arg := range input.Arguments() {
			if v, ok := req.PathParams[arg.Name]; ok {
				if err := doc.Set("arguments."+arg.Name, v); err != nil {
					return err
				}
			}
		}
	}

	if rootField(input.Schema, "modifiers") {
		for name := range input.Modifiers() {
			if vals, ok := req.Query[name]; ok && len(vals) > 0 {
				if err := doc.Set("modifiers."+name, vals[0]); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

// inputRequiredValidatorCache caches the strict container validator per input
// schema. Validators are process-lifetime, matching the dispatch validator
// cache, so the compile/link cost is paid once per schema.
var inputRequiredValidatorCache sync.Map // map[*definition.Schema]*definition.DocumentValidator

// @note #http-20270101-001 issue : Required input sections always fail HTTP validation
// @status resolved
// @priority high
// @tags #http #input #validation
// @author zai
// @see #http-20270101-002
//
// validateRequiredFields builds a strict validator over the input schema's
// materialized map view, where the request envelope sections populated by
// applyEnvelope/BuildInputDocument (arguments from path params, payload from
// the HTTP body) appear as ordinary objects. The previous strict container
// check did not see the flattened section content, so every request against a
// registration whose input section contains required=true fields failed with
// "Required field 'arguments' is missing" / "Required field 'payload' is
// missing" (REQUIRED_FIELD_MISSING), even though the sections were populated
// and the loose dispatch.ValidateInputDocument passed the same document.
//
// Live repro: system:users:user:create and system:apikeys:key:create rejected
// every conforming flat JSON request body. The HTTP layer translates the body
// into the input schema's payload section; clients never nest the body under
// "payload".
//
// validateRequiredFields enforces the schema's required fields on a document
// built from the request. The former JSON round-trip validated required fields
// while decoding; writing fields directly skips that, so this restores it.
//
// Only required checking is wanted here. Unexpected fields and type/enum
// issues are ignored in this pass (the JSON decoder has always skipped unknown
// fields, and the document carries system fields the input schema does not
// declare); type/enum issues are reported by the normal loose validation path.
func validateRequiredFields(s *definition.Schema, doc *document.Document) error {
	v, ok := inputRequiredValidatorCache.Load(s)
	if !ok {
		built, err := definition.NewDocumentValidator(s, definition.PredicateMap{})
		if err != nil {
			return err
		}
		actual, _ := inputRequiredValidatorCache.LoadOrStore(s, built)
		v = actual
	}

	issues, valid := v.(*definition.DocumentValidator).Validate(doc.Data())
	if valid {
		return nil
	}
	required := make([]common.Issue, 0, len(issues))
	for _, issue := range issues {
		if issue.Code == "REQUIRED_FIELD_MISSING" {
			required = append(required, issue)
		}
	}
	if len(required) == 0 {
		return nil
	}
	return validationIssuesError(required)
}

// BuildInputDocument assembles the dispatch document from the request:
//
//   - context.*  : lifted from request headers via contextHeaderCandidates
//   - arguments  : from path parameters
//   - modifiers  : from query parameters
//   - payload    : raw body (JSON or bytes per schema)
//
// Fields are populated directly through the document's setters. JSON payloads
// are decoded in place with the canonical codec (no intermediate JSON object),
// and byte payloads are stored as-is instead of being base64-encoded by a
// json.Marshal round-trip.
func BuildInputDocument(pool *document.DocumentPool, input runtime.Input, req Request) (*document.Document, error) {
	doc, err := pool.New()
	if err != nil {
		return nil, err
	}
	release := func() {
		doc.Release()
	}

	if err := applyEnvelope(doc, input, req); err != nil {
		release()
		return nil, err
	}

	if rootField(input.Schema, "payload") {
		if input.Payload() == definition.FieldTypeBytes {
			if req.Body != nil {
				if err := doc.Set("payload", req.Body); err != nil {
					release()
					return nil, err
				}
			}
		} else if len(req.Body) > 0 {
			// A nil factory is fine here: array-of-object payload children
			// are allocated fresh and released with the document instead of
			// being drawn from the container pool.
			if err := cjson.DecodeJSONField(pool.CompiledSchema(), req.Body, doc.AsContainer(), "payload", nil); err != nil {
				release()
				return nil, err
			}
		}
	}

	if err := validateRequiredFields(input.Schema, doc); err != nil {
		release()
		return nil, err
	}

	// pool.New hashed the empty document; the checksum must cover the
	// fields written above.
	if err := doc.Hash(); err != nil {
		release()
		return nil, err
	}
	return doc, nil
}
