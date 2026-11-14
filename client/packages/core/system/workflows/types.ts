/** A workflow definition stored in the system. */
export interface WorkflowDefinition {
  _id_: string
  /** Human-readable name for the workflow. */
  name: string
  /** Optional description. */
  description?: string
  /** Workflow graph nodes (serialized JSON). */
  nodes: WorkflowNode[]
  /** Workflow graph edges (serialized JSON). */
  edges: WorkflowEdge[]
  tenant_id?: string
  created_at: number
  updated_at: number
  _metadata_: Record<string, unknown>
}

/** Payload for `definition:create` — register and store a workflow. */
export interface RegisterWorkflowPayload {
  /** Human-readable name. */
  name: string
  /** Optional description. */
  description?: string
  /** Workflow graph nodes. */
  nodes: WorkflowNode[]
  /** Workflow graph edges. */
  edges: WorkflowEdge[]
}

/** Payload for `runtime:run` — compile and execute ad-hoc. */
export interface RunWorkflowPayload {
  /** Workflow graph nodes. */
  nodes: WorkflowNode[]
  /** Workflow graph edges. */
  edges: WorkflowEdge[]
}

/** Payload for `runtime:events` — emit a trigger event. */
export interface EmitEventPayload {
  /** Event type name (must match a registered trigger). */
  type: string
  /** Event payload. */
  payload?: Record<string, unknown>
}

// ---------------------------------------------------------------------------
// Hermes wire types (re-exported for convenience)
// ---------------------------------------------------------------------------

export type HandleType = "source" | "target"
export type HandleKind = "executable" | "resource"
export type NodeType = "executable" | "resource"
export type EdgeRole = "flow" | "dependency" | "placeholder"

export interface HandleSpec {
  type: HandleType
  id: string
  label?: string
  kind?: HandleKind
}

export interface WorkflowNode {
  id: string
  type?: NodeType
  data: Record<string, any>
  parentId?: string
  position: { x: number; y: number }
}

export interface WorkflowEdge {
  id: string
  source: string
  sourceHandle?: string
  target: string
  targetHandle?: string
  data?: { role: EdgeRole }
}

// ---------------------------------------------------------------------------
// Run types
// ---------------------------------------------------------------------------

export type RunStatus = "recording" | "complete" | "failed" | "paused"

/** Metadata for a workflow execution run. */
export interface RunMeta {
  run_id: string
  pipeline_id: string
  start_time: number
  end_time?: number
  event_count: number
  status: RunStatus
  metadata?: Record<string, unknown>
}

/** Settlement status of a run. */
export interface RunOutcome {
  ok: boolean
  run_id: string
  status: string
  final_state?: Record<string, unknown>
  error?: string
}

/** A single timeline event. */
export interface TimelineEvent {
  run_id: string
  seq: number
  timestamp: number
  source: string
  type: string
  payload: Record<string, unknown>
  delta?: Record<string, unknown>
}

/** Compiled workflow view. */
export interface CompiledWorkflow {
  workflow_id: string
  label: string
  triggers: number
  pipelines: number
}

// ---------------------------------------------------------------------------
// Node registry types
// ---------------------------------------------------------------------------

/** A single node kind definition from the workflow node registry. */
export interface NodeDefinition {
  kind: string
  label: string
  description?: string
  icon?: string
  config_schema?: Record<string, unknown>
  requirements?: Record<string, unknown>[]
  scope?: string
  type?: string
  body_handle?: string
}

/** Payload for `runtime:invoke` — invoke a workflow trigger directly. */
export interface InvokeWorkflowPayload {
  workflow_id: string
  trigger_id: string
  payload?: Record<string, unknown>
}

/** Payload for `runtime:resume` — resume a paused run. */
export interface ResumeWorkflowPayload {
  run_id: string
  payload?: Record<string, unknown>
}

/** Result of invoking a workflow trigger. */
export interface InvokeWorkflowResult {
  run_id: string
  status: string
  ok: boolean
  error?: string
}

/** Result of resuming a paused run. */
export interface ResumeWorkflowResult {
  run_id: string
  status: string
  ok: boolean
  error?: string
}

// ---------------------------------------------------------------------------
// Secure workflow runtime (spec Phases 2–6)
// ---------------------------------------------------------------------------

/** Capability manifest entry: an opaque registry token (never a raw resource). */
export interface WorkflowCapability {
  token: string
}

/** Payload for `definition:create` / `definition:update` manifest field. */
export type WorkflowManifest = WorkflowCapability[]

/** Approval decision payload for `definition:approve` / `definition:reject`. */
export interface WorkflowDecisionPayload {
  id: string
  reason?: string
}

/** Principal lifecycle payload for suspend/resume/revoke. */
export interface WorkflowPrincipalStatusPayload {
  id: string
  reason?: string
}

/** Workflow runtime health snapshot (Hermes bookkeeping + rebuild + posture). */
export interface WorkflowRuntimeHealth {
  active_runs: number
  paused_runs: number
  pending_pauses: number
  cached_run_metas: number
  cached_outcomes: number
  live_stores: number
  uptime_ms: number
  janitor_running: boolean
  store_grace_ms: number
  run_history_ttl_ms: number
  max_log_age_ms: number
  definition_policy?: string
  fold_snapshots_enabled: boolean
  log_backend?: string
  registered_definitions: string[]
  failed_definitions: string[]
  rebuild_error?: string
  rebuilt_at_ms: number
  tier_pools_saturated: string[]
  capability_tokens: number
  suspended_principals: number
}

/** Durable action-log storage usage. */
export interface WorkflowStorageUsage {
  runs: number
  entries: number
  bytes: number
}

/** Per-run budget counters (Phase 5; bytes covers blob I/O). */
export interface WorkflowRunBudget {
  run_id: string
  calls: number
  docs: number
  dispatches: number
  bytes: number
  exhausted: boolean
  elapsed_ms: number
}

/** Frozen runtime principal snapshot for a run (audit/debug). The trigger
 * token itself is never returned — only whether one was bound. */
export interface WorkflowRunSnapshot {
  run_id: string
  definition_id: string
  principal_id?: string
  tenant_id?: string
  invoker_id?: string
  mode: "client" | "on_behalf_of" | "adhoc"
  tier: "T0" | "T1" | "T2" | "T3"
  manifest_hash?: string
  capabilities: string[]
  has_trigger_token: boolean
}

/** WorkflowDefinition secure-runtime identity fields (spec §3.4). */
export interface WorkflowDefinitionIdentity {
  manifest_ref?: string
  manifest_hash?: string
  tier?: "T0" | "T1" | "T2" | "T3"
  status?: "pending_approval" | "active" | "suspended" | "revoked" | "rejected"
  approved_by?: string
  approved_at?: number
  owner_id?: string
}
