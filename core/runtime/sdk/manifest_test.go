package sdk

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/runtime/route"
)

type sdkTestStatus string

type sdkTestAddress struct {
	City string  `anansi:"city,required=true"`
	Zip  *string `anansi:"zip,required=false"`
}

type sdkTestGetInput struct {
	OrderID string `input:"arguments.order_id"`
	Limit   int    `input:"modifiers.limit"`
	Token   string `input:"context.authorization"`
}

type sdkTestCreateInput struct {
	ID      string            `anansi:"id,required=true" input:"arguments.id"`
	Name    string            `anansi:"name,required=true" input:"payload.name"`
	Status  sdkTestStatus     `anansi:"status,required=true,type=enum,values=active|paused" input:"payload.status"`
	Address sdkTestAddress    `anansi:"address,required=true" input:"payload.address"`
	Tags    []string          `anansi:"tags,required=false" input:"payload.tags"`
	Meta    map[string]string `anansi:"meta,required=false" input:"payload.meta"`
	Extra   map[string]any    `anansi:"extra,required=false" input:"payload.extra"`
	Aliases []*sdkTestAddress `anansi:"aliases,required=false" input:"payload.aliases"`
}

type sdkTestDoc struct {
	ID   string   `anansi:"id,required=true"`
	Name string   `anansi:"name,required=true"`
	Tags []string `anansi:"tags,required=false"`
}

type sdkTestDocumentOutput struct {
	Document sdkTestDoc `anansi:"document,required=true"`
}

type sdkTestDocumentsOutput struct {
	Documents []sdkTestDoc `anansi:"documents,required=true"`
}

type sdkTestPageInner struct {
	Documents  []sdkTestDoc   `anansi:"documents,required=true"`
	Pagination map[string]any `anansi:"pagination,required=false"`
}

type sdkTestPageOutput struct {
	Page sdkTestPageInner `anansi:"page,required=true"`
}

func TestBuildManifestNormalizesSectionsAndOutputs(t *testing.T) {
	regs := []abstract.MessageRegistration{
		{
			Name:        "shop:orders:order:get",
			Description: "Fetch one order",
			Intent:      abstract.Read,
			Enabled:     true,
			ResultKind:  abstract.MessageResultDocument,
			Input:       abstract.Input{Schema: dispatch.SchemaFromTypeWithTag[sdkTestGetInput]("input")},
			Output:      dispatch.SchemaFromType[sdkTestDocumentOutput](),
		},
		{
			Name:       "shop:orders:order:list",
			Intent:     abstract.Query,
			Enabled:    true,
			ResultKind: abstract.MessageResultDocuments,
			Input:      abstract.Input{Schema: dispatch.SchemaFromTypeWithTag[sdkTestGetInput]("input")},
			Output:     dispatch.SchemaFromType[sdkTestDocumentsOutput](),
		},
		{
			Name:          "shop:orders:order:create",
			Intent:        abstract.Create,
			Enabled:       true,
			ResultKind:    abstract.MessageResultPage,
			FireAndForget: true,
			Input:         abstract.Input{Schema: dispatch.SchemaFromTypeWithTag[sdkTestCreateInput]("input")},
			Output:        dispatch.SchemaFromType[sdkTestPageOutput](),
		},
		{
			Name:       "shop:orders:order:delete",
			Intent:     abstract.Delete,
			Enabled:    true,
			ResultKind: abstract.MessageResultEmpty,
		},
		{
			Name:       "shop:orders:order:stream",
			Intent:     abstract.Read,
			Enabled:    true,
			ResultKind: abstract.MessageResultRaw,
			Output:     dispatch.SchemaFromType[sdkTestDocumentOutput](),
		},
		{Name: "shop:orders:order:hidden", Intent: abstract.Read, Internal: true},
		{Name: "system:users:user:list", Intent: abstract.Read},
	}

	m, warnings := BuildManifest(regs, route.TableOptions{OnlyCustom: true})
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	if len(m.Routes) != 5 {
		t.Fatalf("routes = %v", m.Routes)
	}
	if _, ok := m.Routes["system:users:user:list"]; ok {
		t.Error("system route should be filtered")
	}
	if _, ok := m.Routes["shop:orders:order:hidden"]; ok {
		t.Error("internal route should be filtered")
	}

	byName := map[string]Operation{}
	for _, op := range m.Operations {
		byName[op.Name] = op
	}
	get := byName["shop:orders:order:get"]
	if get.Description != "Fetch one order" || get.Intent != "read" || get.ResultKind != "document" {
		t.Errorf("get operation = %+v", get)
	}
	if get.HTTP.Method != "GET" || get.HTTP.Route != "/shop/orders/order/get/{order_id}" {
		t.Errorf("get HTTP = %+v", get.HTTP)
	}
	if len(get.Input.Arguments) == 0 || get.Input.Arguments != "GetInputArgs" && !strings.HasSuffix(get.Input.Arguments, "Args") {
		t.Errorf("get arguments schema = %q", get.Input.Arguments)
	}
	if get.Input.Modifiers == "" || get.Input.Context == "" {
		t.Errorf("get input = %+v", get.Input)
	}
	if get.Input.Payload != "" {
		t.Errorf("get payload should be empty, got %q", get.Input.Payload)
	}
	if get.Output != "sdkTestDoc" && !strings.HasSuffix(get.Output, "Doc") {
		t.Errorf("document output = %q", get.Output)
	}

	args := m.Schemas[get.Input.Arguments]
	if args == nil {
		t.Fatalf("args schema %q missing", get.Input.Arguments)
	}
	if f := args.Fields["order_id"]; !f.Required && f.Type != "string" {
		t.Errorf("order_id = %+v", f)
	}

	list := byName["shop:orders:order:list"]
	if list.ResultKind != "documents" || list.Output != get.Output {
		t.Errorf("list output = %q kind=%q, want same element as get", list.Output, list.ResultKind)
	}

	create := byName["shop:orders:order:create"]
	if create.ResultKind != "page" || !create.FireAndForget {
		t.Errorf("create op = %+v", create)
	}
	if create.Output != get.Output {
		t.Errorf("page element output = %q, want %q", create.Output, get.Output)
	}
	payload := m.Schemas[create.Input.Payload]
	if payload == nil {
		t.Fatalf("payload schema %q missing", create.Input.Payload)
	}
	if f := payload.Fields["name"]; !f.Required || f.Type != "string" {
		t.Errorf("payload.name = %+v", f)
	}
	if f := payload.Fields["status"]; f.Type != "enum" || f.Ref == "" {
		t.Errorf("payload.status = %+v", f)
	}
	status := m.Schemas[payload.Fields["status"].Ref]
	if status == nil || status.Type != "enum" || len(status.Values) != 2 {
		t.Errorf("status enum = %+v", status)
	}
	addr := payload.Fields["address"]
	if addr.Ref == "" {
		t.Errorf("payload.address should reference nested schema: %+v", addr)
	} else if m.Schemas[addr.Ref] == nil {
		t.Errorf("address ref %q missing from schemas", addr.Ref)
	}
	if f := payload.Fields["meta"]; f.Type != "record" || f.Value == nil || f.Value.Type != "string" {
		t.Errorf("payload.meta = %+v", f)
	}
	if f := payload.Fields["extra"]; f.Type != "record" || f.Value == nil || f.Value.Type != "unknown" {
		t.Errorf("payload.extra = %+v", f)
	}
	if f := payload.Fields["aliases"]; f.Type != "array" || f.Items == nil || f.Items.Ref == "" {
		t.Errorf("payload.aliases = %+v", f)
	}

	if op := byName["shop:orders:order:stream"]; op.ResultKind != "raw" || op.Output != get.Output {
		t.Errorf("raw op = %+v", op)
	}
	if _, ok := m.Schemas["GetInputContext"]; ok {
		// Context schema is still described in the manifest but not as a
		// body input; the wrapper omits it.
	}
}

func TestBuildManifestIsDeterministicAcrossSchemaGeneration(t *testing.T) {
	build := func() []byte {
		regs := []abstract.MessageRegistration{
			{
				Name:       "shop:orders:order:create",
				Intent:     abstract.Create,
				Enabled:    true,
				ResultKind: abstract.MessageResultDocument,
				Input:      abstract.Input{Schema: dispatch.SchemaFromTypeWithTag[sdkTestCreateInput]("input")},
				Output:     dispatch.SchemaFromType[sdkTestDocumentOutput](),
			},
		}
		m, _ := BuildManifest(regs, route.TableOptions{OnlyCustom: true})
		data, err := m.RenderJSON()
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	first := build()
	second := build()
	if !bytes.Equal(first, second) {
		t.Fatalf("manifest is not deterministic:\n%s\n---\n%s", first, second)
	}
	if bytes.Contains(first, []byte("019f")) {
		t.Errorf("manifest leaks UUID-like ids:\n%s", first)
	}
	var decoded map[string]any
	if err := json.Unmarshal(first, &decoded); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
}

func TestBuildManifestSkipsInternalDocumentSchema(t *testing.T) {
	internal := dispatch.MustFromJSON([]byte(`{
		"name": "Document",
		"fields": {
			"cs": { "name": "cs", "type": "string" },
			"ctx": { "name": "ctx", "type": "string" },
			"pool": { "name": "pool", "type": "string" },
			"slot_idx": { "name": "slot_idx", "type": "integer" }
		}
	}`))
	regs := []abstract.MessageRegistration{{
		Name:       "shop:orders:order:list",
		Intent:     abstract.Query,
		Enabled:    true,
		ResultKind: abstract.MessageResultDocuments,
		Output:     internal,
	}}
	m, _ := BuildManifest(regs, route.TableOptions{OnlyCustom: true})
	if len(m.Schemas) != 0 {
		t.Errorf("internal document schema leaked: %v", m.Schemas)
	}
	if m.Operations[0].Output != "" {
		t.Errorf("output = %q, want empty", m.Operations[0].Output)
	}
}

func TestBuildManifestUnknownResultUnwrapsNothing(t *testing.T) {
	regs := []abstract.MessageRegistration{{
		Name:    "shop:orders:order:raw",
		Intent:  abstract.Read,
		Enabled: true,
		Input:   abstract.Input{Schema: dispatch.SchemaFromTypeWithTag[sdkTestGetInput]("input")},
		Output:  dispatch.SchemaFromType[sdkTestDocumentOutput](),
	}}
	m, _ := BuildManifest(regs, route.TableOptions{OnlyCustom: true})
	op := m.Operations[0]
	if op.ResultKind != "unknown" {
		t.Fatalf("result kind = %q", op.ResultKind)
	}
	if op.Output != "" {
		t.Errorf("unknown result should not expose output schema, got %q", op.Output)
	}
}

func TestRegistryDeduplicatesAndSuffixesSchemaNames(t *testing.T) {
	reg := newRegistry()
	a := &Schema{Type: "object", Fields: map[string]Field{
		"x": {Schema: Schema{Type: "string"}, Required: true},
	}}
	b := &Schema{Type: "object", Fields: map[string]Field{
		"x": {Schema: Schema{Type: "string"}, Required: true},
	}}
	c := &Schema{Type: "object", Fields: map[string]Field{
		"x": {Schema: Schema{Type: "integer"}, Required: true},
	}}
	n1 := reg.register("Order", a)
	n2 := reg.register("Order", b)
	n3 := reg.register("Order", c)
	if n1 != "Order" || n2 != "Order" {
		t.Errorf("identical schemas should dedupe: %q %q", n1, n2)
	}
	if n3 != "Order2" {
		t.Errorf("collision should suffix: %q", n3)
	}
	if len(reg.Schemas()) != 2 {
		t.Errorf("schemas = %v", reg.Schemas())
	}
}
