package workflows

import (
	"github.com/asaidimu/go-anansi/v8/core/document"
)

// WorkflowCompiledView is the result of compiling a workflow graph.
type WorkflowCompiledView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	WorkflowID             string `anansi:"workflow_id"`
	Label                  string `anansi:"label"`
	Triggers               int    `anansi:"triggers"`
	Pipelines              int    `anansi:"pipelines"`
}

// WorkflowRegisteredView is the result of registering a workflow definition.
type WorkflowRegisteredView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	ID                     string `anansi:"id"`
	WorkflowID             string `anansi:"workflow_id"`
	Message                string `anansi:"message"`
}

// WorkflowRunStartedView is the result of starting an ad-hoc run.
type WorkflowRunStartedView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	RunID                  string `anansi:"run_id"`
}

// WorkflowEventEmittedView is the result of emitting a trigger event.
type WorkflowEventEmittedView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	OK                     bool `anansi:"ok"`
}

// WorkflowAbortedView is the result of aborting a run.
type WorkflowAbortedView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	OK                     bool `anansi:"ok"`
}

// WorkflowRunMetadataView is the metadata for a single run.
type WorkflowRunMetadataView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	RunID                  string         `anansi:"run_id"`
	PipelineID             string         `anansi:"pipeline_id"`
	StartTime              int64          `anansi:"start_time"`
	EndTime                *int64         `anansi:"end_time,omitempty"`
	EventCount             int64          `anansi:"event_count"`
	Status                 string         `anansi:"status"`
	Metadata               map[string]any `anansi:"metadata,omitempty"`
}

// WorkflowRunOutcomeView is the settlement status of a run.
type WorkflowRunOutcomeView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	OK                     bool           `anansi:"ok"`
	RunID                  string         `anansi:"run_id"`
	Status                 string         `anansi:"status"`
	FinalState             map[string]any `anansi:"final_state,omitempty"`
	Error                  string         `anansi:"error,omitempty"`
}

// WorkflowRunEventsView contains timeline events for a run.
type WorkflowRunEventsView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Events                 []map[string]any `anansi:"events"`
}

// WorkflowRunStoreView contains the live state of a run.
type WorkflowRunStoreView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	State                  map[string]any `anansi:"state"`
}

// WorkflowDefinitionView is a stored workflow definition.
type WorkflowDefinitionView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	ID                     string  `anansi:"_id"`
	Name                   string  `anansi:"name"`
	Description            *string `anansi:"description,omitempty"`
	Nodes                  []any   `anansi:"nodes"`
	Edges                  []any   `anansi:"edges"`
	TenantID               *string `anansi:"tenant_id,omitempty"`
	CreatedAt              *int64  `anansi:"created_at,omitempty"`
	UpdatedAt              *int64  `anansi:"updated_at,omitempty"`
}

// WorkflowMessageOutput is a generic message response.
type WorkflowMessageOutput struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Message                string `anansi:"message"`
}

// NodeDefinitionView describes a single workflow node type.
type NodeDefinitionView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Kind                   string           `json:"kind" anansi:"kind"`
	Label                  string           `json:"label" anansi:"label"`
	Description            string           `json:"description,omitempty" anansi:"description,omitempty"`
	Icon                   string           `json:"icon,omitempty" anansi:"icon,omitempty"`
	ConfigSchema           map[string]any   `json:"config_schema,omitempty" anansi:"config_schema,omitempty"`
	Requirements           []map[string]any `json:"requirements,omitempty" anansi:"requirements,omitempty"`
	Scope                  string           `json:"scope,omitempty" anansi:"scope,omitempty"`
	Type                   string           `json:"type,omitempty" anansi:"type,omitempty"`
	BodyHandle             string           `json:"body_handle,omitempty" anansi:"body_handle,omitempty"`
}

// NodeRegistryListView is the list of all registered node definitions.
type NodeRegistryListView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Nodes                  []NodeDefinitionView `anansi:"nodes"`
}

// NodeRegistryGetView is a single node definition.
type NodeRegistryGetView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	NodeDefinitionView
}

// WorkflowRegistryHandlesView is the raw JS object literal for handle computation.
type WorkflowRegistryHandlesView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Code                   string `json:"code" anansi:"code"`
}

// WorkflowRuntimeHasView checks if a workflow is registered.
type WorkflowRuntimeHasView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Has                    bool `anansi:"has"`
}

// WorkflowRuntimeListView lists IDs of registered workflows.
type WorkflowRuntimeListView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	WorkflowIDs            []string `anansi:"workflow_ids"`
}

// WorkflowRuntimeInvokeView is the result of invoking a trigger.
type WorkflowRuntimeInvokeView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	RunID                  string `anansi:"run_id"`
	Status                 string `anansi:"status"`
	OK                     bool   `anansi:"ok"`
	Error                  string `anansi:"error,omitempty"`
}

// WorkflowRuntimeResumeView is the result of resuming a paused run.
type WorkflowRuntimeResumeView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	RunID                  string `anansi:"run_id"`
	Status                 string `anansi:"status"`
	OK                     bool   `anansi:"ok"`
	Error                  string `anansi:"error,omitempty"`
}

// WorkflowRuntimeHealthView is the workflow runtime health snapshot: Hermes
// bookkeeping and retention posture plus the Hestia startup rebuild stats
// (secure workflow runtime spec, Phase 1). Durations are milliseconds.
type WorkflowRuntimeHealthView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	ActiveRuns             int    `anansi:"active_runs"`
	PausedRuns             int    `anansi:"paused_runs"`
	PendingPauses          int    `anansi:"pending_pauses"`
	CachedRunMetas         int    `anansi:"cached_run_metas"`
	CachedOutcomes         int    `anansi:"cached_outcomes"`
	LiveStores             int    `anansi:"live_stores"`
	UptimeMs               int64  `anansi:"uptime_ms"`
	JanitorRunning         bool   `anansi:"janitor_running"`
	StoreGraceMs           int64  `anansi:"store_grace_ms"`
	RunHistoryTTLms        int64  `anansi:"run_history_ttl_ms"`
	MaxLogAgeMs            int64  `anansi:"max_log_age_ms"`
	DefinitionPolicy       string `anansi:"definition_policy"`
	FoldSnapshotsEnabled   bool   `anansi:"fold_snapshots_enabled"`
	LogBackend             string `anansi:"log_backend,omitempty"`
	// Startup rebuild stats from the last holder Start.
	RegisteredDefinitions []string `anansi:"registered_definitions"`
	FailedDefinitions     []string `anansi:"failed_definitions"`
	RebuildError          string   `anansi:"rebuild_error,omitempty"`
	RebuiltAtMs           int64    `anansi:"rebuilt_at_ms"`
	// Phase 6 posture: tier-pool saturation, capability-token count, and
	// durable principal suspensions.
	TierPoolsSaturated  []string `anansi:"tier_pools_saturated"`
	CapabilityTokens    int      `anansi:"capability_tokens"`
	SuspendedPrincipals int      `anansi:"suspended_principals"`
}

// WorkflowRuntimeStorageView is the durable action log footprint
// (UsageReporter capability; approximate by design).
type WorkflowRuntimeStorageView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Runs                   int64 `anansi:"runs"`
	Entries                int64 `anansi:"entries"`
	Bytes                  int64 `anansi:"bytes"`
}

// WorkflowRunBudgetView is a run's budget counters and limits (Phase 5).
type WorkflowRunBudgetView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	RunID                  string `anansi:"run_id"`
	Calls                  int64  `anansi:"calls"`
	Docs                   int64  `anansi:"docs"`
	Dispatches             int64  `anansi:"dispatches"`
	Bytes                  int64  `anansi:"bytes"`
	Exhausted              bool   `anansi:"exhausted"`
	ElapsedMs              int64  `anansi:"elapsed_ms"`
}

// WorkflowRunSnapshotView is the frozen runtime principal of a run
// (audit/debug; the trigger token itself is never returned).
type WorkflowRunSnapshotView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	RunID                  string   `anansi:"run_id"`
	DefinitionID           string   `anansi:"definition_id"`
	PrincipalID            string   `anansi:"principal_id,omitempty"`
	TenantID               string   `anansi:"tenant_id,omitempty"`
	InvokerID              string   `anansi:"invoker_id,omitempty"`
	Mode                   string   `anansi:"mode"`
	Tier                   string   `anansi:"tier"`
	ManifestHash           string   `anansi:"manifest_hash,omitempty"`
	Capabilities           []string `anansi:"capabilities"`
	HasTriggerToken        bool     `anansi:"has_trigger_token"`
}

// WorkflowRunActionLogView lists a run's durable action-log entries.
type WorkflowRunActionLogView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	RunID                  string           `anansi:"run_id"`
	Entries                []map[string]any `anansi:"entries"`
}
