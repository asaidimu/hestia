package sdk

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"

	"github.com/asaidimu/go-anansi/v8/core/schema/definition"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime/route"
)

// OperationInput references the canonical schemas for each input section.
// Sections that are absent are omitted. Context fields are transport metadata
// and are not exposed as typed request body input.
type OperationInput struct {
	Arguments string `json:"arguments,omitempty"`
	Payload   string `json:"payload,omitempty"`
	Modifiers string `json:"modifiers,omitempty"`
	Context   string `json:"context,omitempty"`
}

// Operation is one client-callable message in the canonical manifest.
type Operation struct {
	Name          string         `json:"name"`
	Description   string         `json:"description,omitempty"`
	Intent        string         `json:"intent"`
	ResultKind    string         `json:"result_kind"`
	Enabled       bool           `json:"enabled"`
	FireAndForget bool           `json:"fire_and_forget,omitempty"`
	Streaming     bool           `json:"streaming,omitempty"`
	HTTP          route.RouteDoc `json:"http"`
	Input         OperationInput `json:"input"`
	Output        string         `json:"output,omitempty"`
}

// Manifest is the transport-neutral description of a project's client API.
type Manifest struct {
	Routes     route.Table        `json:"routes"`
	Schemas    map[string]*Schema `json:"schemas"`
	Operations []Operation        `json:"operations"`
}

// RenderJSON renders the manifest as deterministic indented JSON with a
// trailing newline.
func (m *Manifest) RenderJSON() ([]byte, error) {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// BuildManifest converts message registrations into a canonical operation and
// schema manifest. Route filtering (OnlyCustom, ExcludePrefixes, skipping
// Internal registrations) uses the same semantics as route.BuildTable.
func BuildManifest(regs []abstract.MessageRegistration, opts route.TableOptions) (*Manifest, []string) {
	table := route.BuildTable(regs, opts)
	m := &Manifest{
		Routes:     table,
		Schemas:    make(map[string]*Schema),
		Operations: make([]Operation, 0, len(table)),
	}
	reg := newRegistry()

	byName := make(map[string]abstract.MessageRegistration, len(regs))
	for _, r := range regs {
		byName[r.Name] = r
	}
	names := make([]string, 0, len(table))
	for name := range table {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		r := byName[name]
		base := operationTypeName(name)
		var input OperationInput
		if r.Input.Schema != nil {
			inputBase := rootSchemaName(r.Input.Schema, base+"Input")
			input = reg.normalizeInput(r.Input.Schema, inputBase)
		}
		kind := r.ResultKind.Normalized()
		output := ""
		if r.Output != nil && !isInternalDocumentSchema(r.Output) && includeOutputSchema(kind) {
			outBase := rootSchemaName(r.Output, base+"Output")
			output = reg.normalizeOutput(r.Output, kind, outBase)
		}
		op := Operation{
			Name:          name,
			Description:   r.Description,
			Intent:        strings.ToLower(r.Intent.String()),
			ResultKind:    string(kind),
			Enabled:       r.Enabled,
			FireAndForget: r.FireAndForget,
			Streaming:     r.Input.Streaming,
			HTTP:          table[name],
			Input:         input,
			Output:        output,
		}
		m.Operations = append(m.Operations, op)
	}
	m.Schemas = pruneSchemas(reg.Schemas(), m.Operations)
	return m, dedupeWarnings(reg.Warnings())
}

// pruneSchemas keeps only schemas reachable from operation input sections and
// outputs. Envelope DTOs resolved during output unwrapping are dropped.
func pruneSchemas(all map[string]*Schema, ops []Operation) map[string]*Schema {
	reachable := make(map[string]bool)
	var visit func(s *Schema)
	visit = func(s *Schema) {
		if s == nil {
			return
		}
		if s.Ref != "" && !reachable[s.Ref] {
			reachable[s.Ref] = true
			if target, ok := all[s.Ref]; ok {
				visit(target)
			}
		}
		for i := range s.Fields {
			f := s.Fields[i]
			visit(&f.Schema)
		}
		if s.Items != nil {
			visit(s.Items)
		}
		if s.Value != nil {
			visit(s.Value)
		}
		for _, v := range s.Variants {
			visit(v)
		}
	}
	visitRef := func(name string) {
		if name == "" {
			return
		}
		if target, ok := all[name]; ok {
			reachable[name] = true
			visit(target)
		}
	}
	for _, op := range ops {
		visitRef(op.Input.Arguments)
		visitRef(op.Input.Payload)
		visitRef(op.Input.Modifiers)
		visitRef(op.Input.Context)
		visitRef(op.Output)
	}
	out := make(map[string]*Schema, len(reachable))
	for name := range reachable {
		out[name] = all[name]
	}
	return out
}

func includeOutputSchema(kind abstract.MessageResultKind) bool {
	switch kind {
	case abstract.MessageResultDocument, abstract.MessageResultDocuments,
		abstract.MessageResultPage, abstract.MessageResultRaw:
		return true
	default:
		return false
	}
}

func (r *Registry) normalizeInput(root *definition.Schema, base string) OperationInput {
	var out OperationInput
	sections := []struct {
		field  string
		suffix string
		target *string
	}{
		{"arguments", "Args", &out.Arguments},
		{"payload", "Payload", &out.Payload},
		{"modifiers", "Modifiers", &out.Modifiers},
		{"context", "Context", &out.Context},
	}
	hasSection := false
	sectionFields := map[string]bool{}
	for _, sec := range sections {
		_, f := root.FindField(sec.field)
		if f == nil {
			continue
		}
		hasSection = true
		sectionFields[sec.field] = true
		desired := base + sec.suffix
		raw := r.buildFieldSchema(root, *f, desired)
		if isEmptySectionSchema(raw) {
			continue
		}
		if raw.Ref != "" {
			*sec.target = raw.Ref
			continue
		}
		*sec.target = r.register(desired, raw)
	}
	if !hasSection && len(root.Fields) > 0 {
		raw := r.buildObjectFromFields(root, root.Fields, base+"Payload")
		if !isEmptySectionSchema(raw) {
			out.Payload = r.register(base+"Payload", raw)
		}
	} else if !sectionFields["payload"] {
		// Any non-section root fields are treated as payload fields.
		extra := make(map[definition.FieldId]definition.Field)
		for id, f := range root.Fields {
			if !sectionFields[string(f.Name)] {
				extra[id] = f
			}
		}
		if len(extra) > 0 {
			raw := r.buildObjectFromFields(root, extra, base+"Payload")
			if !isEmptySectionSchema(raw) {
				out.Payload = r.register(base+"Payload", raw)
			}
		}
	}
	return out
}

// isEmptySectionSchema reports whether a section resolved to an object with no
// fields; such sections are omitted from operation inputs and wrappers.
func isEmptySectionSchema(s *Schema) bool {
	if s == nil {
		return true
	}
	if s.Ref != "" {
		return false
	}
	return s.Type == "object" && len(s.Fields) == 0
}

func (r *Registry) normalizeOutput(root *definition.Schema, kind abstract.MessageResultKind, base string) string {
	raw := r.buildRootSchema(root, base)
	if raw == nil {
		return ""
	}
	val := r.unwrapOutput(raw, kind)
	if val == nil {
		return ""
	}
	if val.Ref != "" {
		return val.Ref
	}
	// A dereferenced named schema carries its registered name.
	if val.Name != "" {
		if _, ok := r.schemas[val.Name]; ok {
			return val.Name
		}
	}
	cp := cloneSchema(val)
	nameBase := base
	if strings.TrimSpace(root.Name) != "" {
		nameBase = root.Name
	}
	return r.register(nameBase, cp)
}

func (r *Registry) buildRootSchema(root *definition.Schema, base string) *Schema {
	if root == nil {
		return nil
	}
	if len(root.Fields) > 0 {
		s := r.buildObjectFromFields(root, root.Fields, base)
		s.Description = root.Description
		return s
	}
	return nil
}

// normalizeInputSectionRequired reports whether a root input field (by name)
// exists. Small helper kept for tests and future optionality metadata.
func (r *Registry) normalizeInputSectionRequired(root *definition.Schema, name string) bool {
	if root == nil {
		return false
	}
	_, f := root.FindField(name)
	return f != nil && f.Required
}

func dedupeWarnings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, w := range in {
		if seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// operationTypeName converts a message name into a PascalCase identifier hint.
func operationTypeName(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return r == ':' || r == '-' || r == '_' || r == '.'
	})
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		b.WriteString(upperFirst(part))
	}
	return sanitizeTypeName(b.String())
}

func upperFirst(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// lowerFirst lowercases the first rune of s, preserving the rest.
func lowerFirst(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}

// camelIdentifier converts a message-name segment into a camelCase TS
// identifier. It returns "" when the segment cannot form a valid identifier.
func camelIdentifier(segment string) string {
	if segment == "" {
		return ""
	}
	var b strings.Builder
	upperNext := false
	for i, r := range segment {
		switch {
		case unicode.IsLetter(r) || r == '_' || r == '$':
			if i == 0 {
				b.WriteRune(unicode.ToLower(r))
			} else if upperNext {
				b.WriteRune(unicode.ToUpper(r))
			} else {
				b.WriteRune(r)
			}
			upperNext = false
		case unicode.IsDigit(r):
			if i == 0 {
				return ""
			}
			b.WriteRune(r)
			upperNext = false
		case r == '-' || r == '.' || r == ' ':
			upperNext = true
		default:
			return ""
		}
	}
	out := b.String()
	if out == "" || !validJSIdentifier(out) {
		return ""
	}
	return out
}

func validJSIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !(unicode.IsLetter(r) || r == '_' || r == '$') {
				return false
			}
		} else if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$') {
			return false
		}
	}
	return true
}
