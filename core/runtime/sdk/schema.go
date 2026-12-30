// Package sdk builds transport-neutral operation manifests and typed client
// SDK source from hestia message registrations.
package sdk

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/asaidimu/go-anansi/v8/core/schema/definition"

	"github.com/asaidimu/hestia/core/abstract"
)

// Schema is a canonical, UUID-free representation of an anansi schema
// definition. Field maps are keyed by field name; nested named schemas live
// in the manifest's Schemas registry and are referenced with Ref.
type Schema struct {
	Name        string           `json:"name,omitempty"`
	Description string           `json:"description,omitempty"`
	Type        string           `json:"type,omitempty"`
	Ref         string           `json:"$ref,omitempty"`
	Fields      map[string]Field `json:"fields,omitempty"`
	Values      []any            `json:"values,omitempty"`
	Items       *Schema          `json:"items,omitempty"`
	Value       *Schema          `json:"value,omitempty"`
	Variants    []*Schema        `json:"variants,omitempty"`
}

// Field describes one property of an object Schema.
type Field struct {
	Schema
	Required   bool `json:"required,omitempty"`
	Nullable   bool `json:"nullable,omitempty"`
	Deprecated bool `json:"deprecated,omitempty"`
	Unique     bool `json:"unique,omitempty"`
}

// reservedTypeNames are emitted by the SDK file itself or imported as types;
// schema names must not shadow them.
var reservedTypeNames = map[string]bool{
	"DispatchInput":       true,
	"HestiaResponse":      true,
	"RouteDoc":            true,
	"AppRouteName":        true,
	"AppOperation":        true,
	"AppOperationName":    true,
	"AppEnvelope":         true,
	"AppResponseMetadata": true,
	"AppSdkClient":        true,
	"AppRequestOptions":   true,
	"PaginationInfo":      true,
	"Record":              true,
	"Array":               true,
	"Promise":             true,
	"AbortSignal":         true,
	"APP_ROUTES":          true,
	"APP_OPERATIONS":      true,
	"createAppSdk":        true,
	// TypeScript keywords and built-in type names cannot be used as type
	// alias identifiers.
	"any": true, "as": true, "bigint": true, "boolean": true, "break": true,
	"case": true, "catch": true, "class": true, "const": true, "constructor": true,
	"continue": true, "debugger": true, "declare": true, "default": true,
	"delete": true, "do": true, "else": true, "enum": true, "export": true,
	"extends": true, "false": true, "finally": true, "for": true, "from": true,
	"function": true, "get": true, "if": true, "implements": true, "import": true,
	"in": true, "instanceof": true, "interface": true, "let": true, "module": true,
	"never": true, "new": true, "null": true, "number": true, "object": true,
	"of": true, "package": true, "private": true, "protected": true, "public": true,
	"require": true, "return": true, "set": true, "static": true, "string": true,
	"super": true, "switch": true, "symbol": true, "this": true, "throw": true,
	"true": true, "try": true, "type": true, "typeof": true, "undefined": true,
	"var": true, "void": true, "while": true, "with": true, "yield": true,
	"unknown": true,
}

// Registry accumulates canonical schemas while a manifest is built. Identical
// structures are deduplicated under the first name encountered; colliding
// names with different structures get deterministic numeric suffixes.
type Registry struct {
	schemas  map[string]*Schema
	byKey    map[string]string
	warnings []string
	// inProgress tracks nested schemas whose fields are being normalized so
	// self-referential schemas terminate as a named Ref instead of recursing.
	inProgress      map[definition.SchemaId]string
	usedPlaceholder map[definition.SchemaId]bool
}

func newRegistry() *Registry {
	return &Registry{
		schemas:         make(map[string]*Schema),
		byKey:           make(map[string]string),
		inProgress:      make(map[definition.SchemaId]string),
		usedPlaceholder: make(map[definition.SchemaId]bool),
	}
}

// Schemas returns the registered schemas keyed by name.
func (r *Registry) Schemas() map[string]*Schema { return r.schemas }

// Warnings returns non-fatal normalization warnings.
func (r *Registry) Warnings() []string { return r.warnings }

func (r *Registry) warn(format string, args ...any) {
	r.warnings = append(r.warnings, fmt.Sprintf(format, args...))
}

// register stores s under base (sanitized into a TypeScript identifier),
// deduplicating identical structures and suffixing name collisions.
func (r *Registry) register(base string, s *Schema) string {
	if s == nil {
		s = &Schema{Type: "unknown"}
	}
	base = sanitizeTypeName(base)
	if base == "" {
		base = "Anonymous"
	}
	s.Name = ""
	key := structuralKey(s)
	if existing, ok := r.byKey[key]; ok {
		return existing
	}
	name := r.reserveName(base)
	s.Name = name
	r.schemas[name] = s
	r.byKey[key] = name
	return name
}

// reserveName picks the first free TypeScript identifier starting at base,
// suffixing collisions with the first free numeric suffix.
func (r *Registry) reserveName(base string) string {
	base = sanitizeTypeName(base)
	if base == "" {
		base = "Anonymous"
	}
	name := base
	for i := 2; ; i++ {
		if _, exists := r.schemas[name]; !exists && !reservedTypeNames[name] {
			return name
		}
		name = fmt.Sprintf("%s%d", base, i)
	}
}

func structuralKey(s *Schema) string {
	data, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	return string(data)
}

// sanitizeTypeName converts a schema/type hint into a valid TypeScript
// identifier, preserving common Go type names (Anon_Field, UserPublic).
func sanitizeTypeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range name {
		switch {
		case unicode.IsLetter(r) || r == '_' || r == '$':
			b.WriteRune(r)
		case unicode.IsDigit(r):
			if i == 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return ""
	}
	if unicode.IsDigit(rune(out[0])) {
		out = "_" + out
	}
	return out
}

// fieldTypeName converts an anansi FieldType into the canonical schema type
// string used in manifests.
func fieldTypeName(t definition.FieldType) string {
	switch t {
	case definition.FieldTypeString:
		return "string"
	case definition.FieldTypeNumber:
		return "number"
	case definition.FieldTypeInteger:
		return "integer"
	case definition.FieldTypeDecimal:
		return "decimal"
	case definition.FieldTypeBoolean:
		return "boolean"
	case definition.FieldTypeArray:
		return "array"
	case definition.FieldTypeEnum:
		return "enum"
	case definition.FieldTypeObject:
		return "object"
	case definition.FieldTypeRecord:
		return "record"
	case definition.FieldTypeUnion:
		return "union"
	case definition.FieldTypeComposite:
		return "composite"
	case definition.FieldTypeGeometry:
		return "geometry"
	case definition.FieldTypeBytes:
		return "bytes"
	default:
		return "unknown"
	}
}

func literalValues(values definition.LiteralValues) []any {
	if len(values) == 0 {
		return nil
	}
	out := make([]any, 0, len(values))
	for _, v := range values {
		out = append(out, v.Value())
	}
	return out
}

// sortedFields returns a schema's fields in name order so normalization and
// nested-schema registration are deterministic.
func sortedFields(fields map[definition.FieldId]definition.Field) []definition.Field {
	order := make([]string, 0, len(fields))
	byName := make(map[string]definition.Field, len(fields))
	for _, f := range fields {
		name := string(f.Name)
		order = append(order, name)
		byName[name] = f
	}
	sort.Strings(order)
	out := make([]definition.Field, 0, len(order))
	for _, name := range order {
		out = append(out, byName[name])
	}
	return out
}

// buildObjectFromFields constructs an unregistered object Schema from anansi
// fields. Nested named schemas encountered while resolving field types are
// registered normally.
func (r *Registry) buildObjectFromFields(root *definition.Schema, fields map[definition.FieldId]definition.Field, nameHint string) *Schema {
	s := &Schema{Type: "object", Fields: make(map[string]Field, len(fields))}
	for _, f := range sortedFields(fields) {
		name := string(f.Name)
		s.Fields[name] = r.normalizeField(root, f, nameHint+"_"+name)
	}
	return s
}

func (r *Registry) normalizeField(root *definition.Schema, f definition.Field, nameHint string) Field {
	s := r.resolveFieldType(root, f, nameHint)
	if s.Description == "" {
		s.Description = f.Description
	}
	nullable := f.Nullable != nil && *f.Nullable
	return Field{
		Schema:     *s,
		Required:   f.Required,
		Nullable:   nullable,
		Deprecated: f.Deprecated,
		Unique:     f.Unique,
	}
}

// resolveFieldType resolves a field's type/schema reference into a canonical
// Schema. Named object/enum definitions are registered and returned as refs.
func (r *Registry) resolveFieldType(root *definition.Schema, f definition.Field, nameHint string) *Schema {
	typ := fieldTypeName(f.Type)
	switch typ {
	case "array":
		item := r.resolveElementRef(root, f.Schema, nameHint)
		return &Schema{Type: "array", Items: item}
	case "record":
		if f.Schema.IsZero() {
			return &Schema{Type: "record", Value: &Schema{Type: "unknown"}}
		}
		value := r.resolveElementRef(root, f.Schema, nameHint)
		return &Schema{Type: "record", Value: value}
	case "union", "composite":
		if !f.Schema.IsZero() {
			return r.resolveSchemaRef(root, f.Type, f.Schema, nameHint)
		}
		r.warn("schema %s: %s has no variants; using unknown", nameHint, typ)
		return &Schema{Type: "unknown"}
	case "enum":
		if !f.Schema.IsZero() {
			return r.resolveSchemaRef(root, f.Type, f.Schema, nameHint)
		}
		r.warn("schema %s: enum has no values; using unknown", nameHint)
		return &Schema{Type: "unknown"}
	}
	if !f.Schema.IsZero() {
		return r.resolveSchemaRef(root, f.Type, f.Schema, nameHint)
	}
	return &Schema{Type: typ}
}

// resolveElementRef resolves the element/value type of an array or record
// field, which may reference a nested schema or carry an inline descriptor.
func (r *Registry) resolveElementRef(root *definition.Schema, fr definition.FieldSchemaReference, nameHint string) *Schema {
	if fr.IsZero() {
		return &Schema{Type: "unknown"}
	}
	if ref, ok := fr.Value().(definition.SchemaReference); ok {
		return r.resolveSingleRef(root, 0, ref, nameHint)
	}
	return r.resolveSchemaRef(root, 0, fr, nameHint)
}

func (r *Registry) resolveSchemaRef(root *definition.Schema, declared definition.FieldType, fr definition.FieldSchemaReference, nameHint string) *Schema {
	val := fr.Value()
	switch v := val.(type) {
	case definition.SchemaReference:
		return r.resolveSingleRef(root, declared, v, nameHint)
	case []definition.SchemaReference:
		kind := fieldTypeName(declared)
		if kind != "union" && kind != "composite" {
			if kind == "unknown" || kind == "" {
				kind = "union"
			}
		}
		s := &Schema{Type: kind}
		for _, ref := range v {
			variant := r.resolveSingleRef(root, 0, ref, nameHint)
			s.Variants = append(s.Variants, variant)
		}
		if len(s.Variants) == 0 {
			r.warn("schema %s: %s has no variants; using unknown", nameHint, kind)
			return &Schema{Type: "unknown"}
		}
		return s
	default:
		return &Schema{Type: fieldTypeName(declared)}
	}
}

func (r *Registry) resolveSingleRef(root *definition.Schema, declared definition.FieldType, ref definition.SchemaReference, nameHint string) *Schema {
	if ref.ID != "" {
		if name, ok := r.inProgress[ref.ID]; ok {
			r.usedPlaceholder[ref.ID] = true
			typ := "object"
			if nested, ok := root.Schemas[ref.ID]; ok && (nested.Type == definition.FieldTypeEnum || len(nested.Values) > 0) {
				typ = "enum"
			}
			return &Schema{Type: typ, Ref: name}
		}
		nested, ok := root.Schemas[ref.ID]
		if !ok {
			r.warn("schema %s: missing nested schema reference %s; using unknown", nameHint, ref.ID)
			return &Schema{Type: "unknown"}
		}
		return r.resolveNested(root, ref.ID, nested, nameHint)
	}
	// Inline reference: either an enum descriptor ({type, values}) or a
	// primitive/container descriptor ({type}).
	if declared == definition.FieldTypeEnum || len(ref.Values) > 0 {
		values := literalValues(ref.Values)
		if len(values) == 0 {
			r.warn("schema %s: enum has no values; using unknown", nameHint)
			return &Schema{Type: "unknown"}
		}
		name := nameHint
		if name == "" {
			name = "Enum"
		}
		refName := r.register(name, &Schema{Type: "enum", Values: values})
		return &Schema{Type: "enum", Ref: refName}
	}
	if ref.Type != 0 && ref.Type != definition.FieldTypeObject {
		return &Schema{Type: fieldTypeName(ref.Type)}
	}
	if declared == definition.FieldTypeObject {
		return &Schema{Type: "object"}
	}
	if ref.Type != 0 {
		return &Schema{Type: fieldTypeName(ref.Type)}
	}
	return &Schema{Type: "unknown"}
}

// resolveNested converts a nested schema definition from root.Schemas into a
// canonical Schema. Struct-like schemas and named enums are registered and
// returned as refs; primitive descriptors stay inline.
func (r *Registry) resolveNested(root *definition.Schema, id definition.SchemaId, nested definition.NestedSchema, nameHint string) *Schema {
	if len(nested.Fields) > 0 {
		name := nested.Name
		if name == "" {
			name = nameHint
		}
		// Reserve a placeholder before normalizing fields so recursive
		// references resolve to this schema's name.
		reserved := r.reserveName(name)
		r.schemas[reserved] = &Schema{Type: "object", Name: reserved}
		r.inProgress[id] = reserved
		s := r.buildObjectFromFields(root, nested.Fields, nested.Name)
		used := r.usedPlaceholder[id]
		delete(r.inProgress, id)
		delete(r.usedPlaceholder, id)
		if nested.Description != "" {
			s.Description = nested.Description
		}
		if !used {
			delete(r.schemas, reserved)
			ref := r.register(name, s)
			return &Schema{Type: "object", Ref: ref}
		}
		s.Name = reserved
		r.schemas[reserved] = s
		r.byKey[structuralKey(s)] = reserved
		return &Schema{Type: "object", Ref: reserved}
	}
	if nested.Type == definition.FieldTypeEnum || len(nested.Values) > 0 {
		values := literalValues(nested.Values)
		if len(values) == 0 {
			r.warn("schema %s: enum %q has no values; using unknown", nameHint, nested.Name)
			return &Schema{Type: "unknown"}
		}
		s := &Schema{Type: "enum", Values: values}
		if nested.Description != "" {
			s.Description = nested.Description
		}
		name := nested.Name
		if name == "" {
			name = nameHint
		}
		if name == "" {
			name = "Enum"
		}
		ref := r.register(name, s)
		return &Schema{Type: "enum", Ref: ref}
	}
	if nested.Type != 0 {
		return &Schema{Type: fieldTypeName(nested.Type)}
	}
	return &Schema{Type: "unknown"}
}

// buildInlineField returns an unregistered canonical schema for a field (used
// for input section roots). Nested named schemas in its fields are registered
// normally.
func (r *Registry) buildFieldSchema(root *definition.Schema, f definition.Field, nameHint string) *Schema {
	if !f.Schema.IsZero() {
		if ref, ok := f.Schema.Value().(definition.SchemaReference); ok && ref.ID != "" {
			if nested, exists := root.Schemas[ref.ID]; exists {
				if len(nested.Fields) > 0 {
					s := r.buildObjectFromFields(root, nested.Fields, nameHint)
					if nested.Description != "" {
						s.Description = nested.Description
					}
					return s
				}
				if nested.Type == definition.FieldTypeEnum || len(nested.Values) > 0 {
					values := literalValues(nested.Values)
					return &Schema{Type: "enum", Values: values}
				}
				if nested.Type != 0 {
					return &Schema{Type: fieldTypeName(nested.Type)}
				}
			}
		}
	}
	resolved := r.resolveFieldType(root, f, nameHint)
	// If resolving produced a ref to an already-registered named schema, use
	// that schema directly.
	if resolved.Ref != "" {
		if existing, ok := r.schemas[resolved.Ref]; ok {
			return cloneSchema(existing)
		}
	}
	return resolved
}

func cloneSchema(s *Schema) *Schema {
	if s == nil {
		return nil
	}
	data, err := json.Marshal(s)
	if err != nil {
		return &Schema{Type: "unknown"}
	}
	var out Schema
	if err := json.Unmarshal(data, &out); err != nil {
		return &Schema{Type: "unknown"}
	}
	out.Name = ""
	return &out
}

// isInternalDocumentSchema reports whether s is the reflected schema of
// anansi's internal document.Document type, which leaks storage internals and
// is not a wire DTO. Generated typed documents handlers emit it because their
// Go return type is []*document.Document.
func isInternalDocumentSchema(s *definition.Schema) bool {
	if s == nil {
		return false
	}
	if s.Name != "Document" {
		return false
	}
	for _, name := range []string{"cs", "ctx", "pool", "slot_idx", "effective_schema"} {
		if _, f := s.FindField(name); f != nil {
			return true
		}
	}
	return false
}

// rootSchemaName picks a base name for an unnamed root schema.
func rootSchemaName(root *definition.Schema, fallback string) string {
	if root != nil && strings.TrimSpace(root.Name) != "" {
		return root.Name
	}
	return fallback
}

// unwrapOutput picks the value schema described by a result kind from a
// normalized root output schema. Envelope DTOs ({document: ...},
// {documents: [...]}, {page: ...}) are unwrapped so the operation output type
// describes the actual wire element/document/page payload.
func (r *Registry) unwrapOutput(root *Schema, kind abstract.MessageResultKind) *Schema {
	if root == nil {
		return nil
	}
	fields := func(name string) (Field, bool) {
		f, ok := root.Fields[name]
		return f, ok
	}
	if kind == abstract.MessageResultRaw && len(root.Fields) == 1 {
		if _, ok := fields("document"); ok {
			kind = abstract.MessageResultDocument
		} else if _, ok := fields("documents"); ok {
			kind = abstract.MessageResultDocuments
		} else if _, ok := fields("page"); ok {
			kind = abstract.MessageResultPage
		}
	}
	switch kind {
	case abstract.MessageResultDocument:
		if f, ok := fields("document"); ok && len(root.Fields) == 1 {
			return r.derefSchema(f.Schema)
		}
	case abstract.MessageResultDocuments:
		if f, ok := fields("documents"); ok && len(root.Fields) == 1 {
			elem := r.derefSchema(f.Schema)
			if elem.Type == "array" && elem.Items != nil {
				return r.derefSchema(*elem.Items)
			}
			return elem
		}
		// A handful of documents schemas are declared as an array root.
		if root.Type == "array" && root.Items != nil {
			return r.derefSchema(*root.Items)
		}
	case abstract.MessageResultPage:
		if f, ok := fields("page"); ok && len(root.Fields) == 1 {
			page := r.derefSchema(f.Schema)
			// Some page envelopes nest the standard {documents, pagination}
			// shape; prefer the document element when present.
			if page.Type == "object" {
				if docs, hasDocs := page.Fields["documents"]; hasDocs {
					elem := r.derefSchema(docs.Schema)
					if elem.Type == "array" && elem.Items != nil {
						return r.derefSchema(*elem.Items)
					}
					return elem
				}
			}
			return page
		}
		if docs, ok := fields("documents"); ok && len(root.Fields) == 1 {
			elem := r.derefSchema(docs.Schema)
			if elem.Type == "array" && elem.Items != nil {
				return r.derefSchema(*elem.Items)
			}
			return elem
		}
	}
	return root
}

// derefSchema follows a top-level named ref so callers can inspect fields or
// item shapes. The returned schema keeps its Ref when it is named.
func (r *Registry) derefSchema(s Schema) *Schema {
	if s.Ref != "" {
		if named, ok := r.schemas[s.Ref]; ok {
			return named
		}
	}
	cp := s
	return &cp
}
