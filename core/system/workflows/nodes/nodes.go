// Package nodes registers the hestia.* workflow node kinds (spec Phase 4):
// the only paths workflow code has into platform capabilities. Every call
// goes through the interceptor (authorize → tenant gate → budget reserve →
// execute → audit), so raw collection names, unlisted messages, and
// unbounded results are structurally impossible from a workflow.
//
// The nodes are registered during SystemModule.Setup (Register below), NOT
// in package init: without a wired harness they must not exist in the
// registry, and Compile rejects unknown hestia.* kinds (fail closed).
package nodes

import (
	"context"
	"errors"
	"fmt"

	"github.com/asaidimu/hermes/pkg/nodekit"
	"github.com/asaidimu/hermes/pkg/store"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/system/workflows/budget"
	"github.com/asaidimu/hestia/core/system/workflows/interceptor"
)

// Harness carries the interceptor the nodes execute through. It is wired
// once during Setup; nodes refuse to run without it (fail closed).
type Harness struct {
	Interceptor *interceptor.Interceptor
	Log         *zap.Logger
}

var harness interceptorHarness

type interceptorHarness struct {
	h *Harness
}

// SetHarness wires the interceptor harness (called from Setup).
func SetHarness(h *Harness) { harness.h = h }

func getHarness() (*Harness, error) {
	if harness.h == nil || harness.h.Interceptor == nil {
		return nil, errors.New("workflow node harness is not wired; hestia.* nodes are unavailable")
	}
	return harness.h, nil
}

// mapRateLimited renders a budget exhaustion as the consequence-matrix
// outcome: RateLimited{scope:"run"} with a retry hint.
func mapRunError(err error) error {
	if errors.Is(err, budget.ErrBudgetExhausted) {
		return fmt.Errorf("RateLimited{scope: %q, retry_after: %q}: %w", "run", "60s", err)
	}
	if errors.Is(err, budget.ErrSuspended) {
		return err
	}
	return err
}

// HestiaCollectionConfig is the typed config of the hestia.collection node:
// {cap, op, args} — the cap resolves through the registry; a raw collection
// name is never accepted (SanitizeToken rejects leading-underscore names and
// the registry resolves only known tokens).
type HestiaCollectionConfig struct {
	Cap  string         `config:"cap"`
	Op   string         `config:"op"`
	Args map[string]any `config:"args"`
}

// HestiaDispatchConfig is the typed config of the hestia.dispatch node:
// {cap, args} — the cap resolves to exactly one concrete message + schema.
type HestiaDispatchConfig struct {
	Cap  string         `config:"cap"`
	Args map[string]any `config:"args"`
}

var CollectionNode = nodekit.Define(nodekit.TypedDefinition[HestiaCollectionConfig]{
	Kind:        "hestia.collection",
	Effect:      nodekit.EffectSideEffecting,
	Label:       "Hestia Collection",
	Description: "Read/count platform collection data through a granted capability token.",
	Type:        "executable",
	BodyHandle:  "do",
	Handles: func(cfg *HestiaCollectionConfig) []nodekit.HandleSpec {
		return []nodekit.HandleSpec{
			{Type: nodekit.HandleTarget, ID: ""},
			{Type: nodekit.HandleSource, ID: "do", Label: "do"},
		}
	},
	Run: runCollection,
})

// HestiaBlobConfig is the typed config of the hestia.blob node: {cap, op,
// args} — full blob I/O (put/get/head/list/delete) against the one namespace
// the token grants. Payloads are base64 (content_b64) or plain text
// (content); every byte is budgeted.
type HestiaBlobConfig struct {
	Cap  string         `config:"cap"`
	Op   string         `config:"op"`
	Args map[string]any `config:"args"`
}

var DispatchNode = nodekit.Define(nodekit.TypedDefinition[HestiaDispatchConfig]{
	Kind:        "hestia.dispatch",
	Effect:      nodekit.EffectSideEffecting,
	Label:       "Hestia Dispatch",
	Description: "Dispatch one platform message through a granted capability token, via the normal auth chain.",
	Type:        "executable",
	BodyHandle:  "do",
	Handles: func(cfg *HestiaDispatchConfig) []nodekit.HandleSpec {
		return []nodekit.HandleSpec{
			{Type: nodekit.HandleTarget, ID: ""},
			{Type: nodekit.HandleSource, ID: "do", Label: "do"},
		}
	},
	Run: runDispatch,
})

func runCollection(ctx context.Context, nCtx *nodekit.TypedRunContext[HestiaCollectionConfig]) (store.Mutator, error) {
	h, err := getHarness()
	if err != nil {
		return nil, err
	}
	out, err := h.Interceptor.CollectionOp(ctx, nCtx.RunID, nCtx.Config.Cap, nCtx.Config.Op, nCtx.Config.Args)
	if err != nil {
		return nil, mapRunError(err)
	}
	return store.SetValue("result", out), nil
}

func runDispatch(ctx context.Context, nCtx *nodekit.TypedRunContext[HestiaDispatchConfig]) (store.Mutator, error) {
	h, err := getHarness()
	if err != nil {
		return nil, err
	}
	out, err := h.Interceptor.Dispatch(ctx, nCtx.RunID, nCtx.Config.Cap, nCtx.Config.Args)
	if err != nil {
		return nil, mapRunError(err)
	}
	return store.SetValue("result", out), nil
}

var BlobNode = nodekit.Define(nodekit.TypedDefinition[HestiaBlobConfig]{
	Kind:        "hestia.blob",
	Effect:      nodekit.EffectSideEffecting,
	Label:       "Hestia Blob",
	Description: "Read and write blob data through a granted capability token (put/get/head/list/delete).",
	Type:        "executable",
	BodyHandle:  "do",
	Handles: func(cfg *HestiaBlobConfig) []nodekit.HandleSpec {
		return []nodekit.HandleSpec{
			{Type: nodekit.HandleTarget, ID: ""},
			{Type: nodekit.HandleSource, ID: "do", Label: "do"},
		}
	},
	Run: runBlob,
})

func runBlob(ctx context.Context, nCtx *nodekit.TypedRunContext[HestiaBlobConfig]) (store.Mutator, error) {
	h, err := getHarness()
	if err != nil {
		return nil, err
	}
	out, err := h.Interceptor.BlobOp(ctx, nCtx.RunID, nCtx.Config.Cap, nCtx.Config.Op, nCtx.Config.Args)
	if err != nil {
		return nil, mapRunError(err)
	}
	return store.SetValue("result", out), nil
}

// Register installs the hestia.* node kinds in the nodekit registry. Called
// during SystemModule.Setup — before that, Compile rejects the kinds as
// unknown (fail closed).
func Register() {
	nodekit.Register(CollectionNode)
	nodekit.Register(DispatchNode)
	nodekit.Register(BlobNode)
}

// Kinds lists the hestia.* node kinds this package provides.
func Kinds() []string { return []string{"hestia.collection", "hestia.dispatch", "hestia.blob"} }
