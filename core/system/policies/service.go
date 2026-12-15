package policies

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/go-iam/v2/iam"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	"github.com/asaidimu/hestia/core/system/policies/model"
)

// PoliciesService is the service for the IAM policy/rule/binding domain. It
// resolves the shared PolicyModel, permission manager, and live rules from the
// runtime DI container — the same instances the module builds during boot
// (initPolicyInfra), so reads/writes go through the live repositories and stay
// in sync with the access controller.
type PoliciesService struct {
	model  *PolicyModel
	perm   runtime.ReloadablePermissionManager
	live   iam.RuleSet[iam.FunctionRule]
	logger *zap.Logger
}

func NewPoliciesService(rt abstract.Container) (*PoliciesService, error) {
	m := abstract.MustResolve[*PolicyModel](rt)
	perm := abstract.MustResolve[runtime.ReloadablePermissionManager](rt)
	live := abstract.MustResolve[iam.RuleSet[iam.FunctionRule]](rt)
	logger := abstract.MustResolve[*zap.Logger](rt)

	return &PoliciesService{model: m, perm: perm, live: live, logger: logger}, nil
}

// GetBinding returns the metadata for a registered operation binding.
//
// @hestia.register(
//
//	name="system:policies:binding:get",
//	intent="read",
//	rule="root",
//	description="Get binding info",
//	resource_id="name",
//
// )
func (s *PoliciesService) GetBinding(ctx context.Context, msg abstract.Message, input *model.PolicyBindingGetInput) (*model.BindingView, error) {
	b, err := s.model.GetBinding(ctx, input.Name)
	if err != nil {
		return nil, err
	}
	return document.New(&model.BindingView{Name: b.Name, Description: b.Description}), nil
}

// ListBindings lists all registered operation bindings.
//
// @hestia.register(
//
//	name="system:policies:binding:list",
//	intent="read",
//	rule="root",
//	description="List all bindings",
//
// )
func (s *PoliciesService) ListBindings(ctx context.Context, msg abstract.Message, input *model.PolicyBindingListInput) (*model.BindingListDocument, error) {
	bindings, err := s.model.ListBindings(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]model.BindingView, len(bindings))
	for i, b := range bindings {
		items[i] = model.BindingView{Name: b.Name, Description: b.Description}
	}
	return document.New(&model.BindingListDocument{Bindings: items}), nil
}

// ValidateRule validates a CEL rule expression or rule node against live rules.
//
// @hestia.register(
//
//	name="system:policies:rule:validate",
//	intent="check",
//	rule="root",
//	description="Validate a CEL rule expression",
//
// )
func (s *PoliciesService) ValidateRule(ctx context.Context, msg abstract.Message, input *model.PolicyValidateInput) (*model.PolicyValidateResult, error) {
	payload := input.Payload
	if payload == nil {
		return nil, common.NewSystemError("VALIDATION_ERROR", "request body is required")
	}

	contextRaw, _ := payload["context"].(map[string]any)
	identity, _ := contextRaw["identity"].(map[string]any)
	resource, _ := contextRaw["resource"].(map[string]any)
	env, _ := contextRaw["environment"].(map[string]any)

	req := iam.AccessRequest{
		Identity:    identity,
		Resource:    resource,
		Environment: env,
	}

	switch rule := payload["rule"].(type) {
	case string:
		fn, err := CompileCEL(rule)
		if err != nil {
			return document.New(&model.PolicyValidateResult{
				Valid:  false,
				Result: false,
				Error:  err.Error(),
			}), nil
		}
		return document.New(&model.PolicyValidateResult{
			Valid:  true,
			Result: fn(req),
		}), nil
	case map[string]any:
		b, _ := json.Marshal(rule)
		var node RuleNode
		if err := json.Unmarshal(b, &node); err != nil {
			return nil, common.NewSystemError("VALIDATION_ERROR", "invalid rule node: "+err.Error())
		}
		fn, err := compileValidateNode(&node, s.live)
		if err != nil {
			return document.New(&model.PolicyValidateResult{
				Valid:  false,
				Result: false,
				Error:  err.Error(),
			}), nil
		}
		if fn == nil {
			return nil, common.NewSystemError("VALIDATION_ERROR", "invalid rule node")
		}
		return document.New(&model.PolicyValidateResult{
			Valid:  true,
			Result: fn(req),
		}), nil
	default:
		return nil, common.NewSystemError("VALIDATION_ERROR", "rule must be a CEL string or a rule object")
	}
}

// compileValidateNode recursively compiles a rule tree node into a function.
func compileValidateNode(node *RuleNode, liveRules iam.RuleSet[iam.FunctionRule]) (iam.FunctionRule, error) {
	if node == nil {
		return nil, common.NewSystemError("VALIDATION_ERROR", "nil rule node")
	}
	switch node.Type {
	case "ref":
		if liveRules == nil {
			return nil, common.NewSystemError("VALIDATION_ERROR", fmt.Sprintf("ref %q not found — no live rules available", node.Name))
		}
		fn, ok := liveRules.Get(node.Name)
		if !ok {
			return nil, common.NewSystemError("VALIDATION_ERROR", fmt.Sprintf("ref %q not found in live rules", node.Name))
		}
		return fn, nil
	case "cel":
		return CompileCEL(node.Expression)
	}
	if node.Operator == "" {
		return nil, common.NewSystemError("VALIDATION_ERROR", "rule node must have expression, type, or operator")
	}
	fns := make([]iam.FunctionRule, len(node.Conditions))
	for i, child := range node.Conditions {
		fn, err := compileValidateNode(&child, liveRules)
		if err != nil {
			return nil, common.SystemErrorFrom(err).WithOperation("compileValidateNode").WithPath(fmt.Sprintf("conditions[%d]", i))
		}
		fns[i] = fn
	}
	return combineRules(node.Operator, fns), nil
}

// combineRules combines a set of function rules under the given operator.
func combineRules(op string, fns []iam.FunctionRule) iam.FunctionRule {
	switch op {
	case "and":
		return func(req iam.AccessRequest) bool {
			if len(fns) == 0 {
				return false
			}
			for _, fn := range fns {
				if !fn(req) {
					return false
				}
			}
			return true
		}
	case "or":
		return func(req iam.AccessRequest) bool {
			for _, fn := range fns {
				if fn(req) {
					return true
				}
			}
			return false
		}
	}
	return func(i iam.AccessRequest) bool { return false }
}

// ListRules lists all policy rules.
//
// @hestia.register(
//
//	name="system:policies:rule:list",
//	intent="read",
//	rule="root",
//	description="List all rules",
//
// )
func (s *PoliciesService) ListRules(ctx context.Context, msg abstract.Message, input *model.PolicyRuleListInput) (*model.RuleListDocument, error) {
	rules, err := s.model.ListRules(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]model.PolicyRuleView, len(rules))
	for i, rule := range rules {
		items[i] = RuleToView(rule)
	}
	return document.New(&model.RuleListDocument{Rules: items}), nil
}

// GetRule returns a policy rule by name.
//
// @hestia.register(
//
//	name="system:policies:rule:get",
//	intent="read",
//	rule="root",
//	description="Get a policy rule",
//	resource_id="name",
//
// )
func (s *PoliciesService) GetRule(ctx context.Context, msg abstract.Message, input *model.PolicyRuleGetInput) (*model.PolicyRuleView, error) {
	rule, err := s.model.GetRule(ctx, input.Name)
	if err != nil {
		return nil, err
	}
	v := RuleToView(rule)
	return document.New(&v), nil
}

// CreateRule creates a policy rule.
//
// @hestia.register(
//
//	name="system:policies:rule:create",
//	intent="create",
//	rule="root",
//	description="Create a policy rule",
//	resource_id="name",
//
// )
func (s *PoliciesService) CreateRule(ctx context.Context, msg abstract.Message, input *model.PolicyRuleCreateInput) (*model.PolicyRuleView, error) {
	name := input.Name
	body := input.Payload
	ruleType, _ := body["ruleType"].(string)
	if ruleType == "" {
		ruleType = "simple"
	}
	syntax, _ := body["syntax"].(string)
	expression, _ := body["expression"].(string)
	description, _ := body["description"].(string)

	var rules *RuleNode
	if rawRules, exists := body["rules"]; exists {
		if b, err := json.Marshal(rawRules); err == nil {
			json.Unmarshal(b, &rules)
		}
	}

	rule := PolicyRule{
		Name:        name,
		RuleType:    ruleType,
		Syntax:      syntax,
		Expression:  expression,
		Rules:       rules,
		Description: description,
	}
	created, err := s.model.CreateRule(ctx, rule)
	if err != nil {
		return nil, err
	}
	v := RuleToView(created)
	return document.New(&v), nil
}

// UpdateRule updates a policy rule.
//
// @hestia.register(
//
//	name="system:policies:rule:update",
//	intent="update",
//	rule="root",
//	description="Update a policy rule",
//	resource_id="name",
//
// )
func (s *PoliciesService) UpdateRule(ctx context.Context, msg abstract.Message, input *model.PolicyRuleUpdateInput) (*model.PolicyRuleView, error) {
	name := input.Name
	body := input.Payload

	// Partial update: only keys present in the payload are changed, so a
	// caller editing one field cannot wipe a stored composite rule tree.
	patch := PolicyRulePatch{}
	if v, ok := body["ruleType"].(string); ok {
		patch.RuleType = &v
	}
	if v, ok := body["syntax"].(string); ok {
		patch.Syntax = &v
	}
	if v, ok := body["expression"].(string); ok {
		patch.Expression = &v
	}
	if v, ok := body["description"].(string); ok {
		patch.Description = &v
	}
	if v, ok := body["protected"].(bool); ok {
		patch.Protected = &v
	}
	if rawRules, exists := body["rules"]; exists {
		if rawRules == nil {
			patch.ClearRules = true
		} else {
			b, err := json.Marshal(rawRules)
			if err != nil {
				return nil, ErrMarshalRuleNode.WithOperation("UpdateRule").WithCause(err)
			}
			var node RuleNode
			if err := json.Unmarshal(b, &node); err != nil {
				return nil, common.NewSystemError("INVALID_RULES", "rules payload is not a valid rule node").
					WithOperation("UpdateRule").
					WithCause(err)
			}
			patch.Rules = &node
		}
	}

	updated, err := s.model.UpdateRule(ctx, name, patch)
	if err != nil {
		return nil, err
	}
	v := RuleToView(updated)
	return document.New(&v), nil
}

// DeleteRule deletes a policy rule.
//
// @hestia.register(
//
//	name="system:policies:rule:delete",
//	intent="delete",
//	rule="root",
//	description="Delete a policy rule",
//	resource_id="name",
//
// )
func (s *PoliciesService) DeleteRule(ctx context.Context, msg abstract.Message, input *model.PolicyRuleDeleteInput) (*model.RuleDeletedResult, error) {
	if err := s.model.DeleteRule(ctx, input.Name); err != nil {
		return nil, err
	}
	return document.New(&model.RuleDeletedResult{Name: input.Name}), nil
}

// Reload reloads policies from the database into the permission manager.
//
// @hestia.register(
//
//	name="system:policies:reload",
//	intent="read",
//	rule="root",
//	description="Reload policies from database",
//
// )
func (s *PoliciesService) Reload(ctx context.Context, msg abstract.Message, input *model.PolicyReloadInput) (*model.PolicyReloadResult, error) {
	if err := s.perm.Reload(ctx); err != nil {
		return nil, err
	}

	dbRules, err := s.model.ListRules(ctx)
	if err != nil {
		return nil, err
	}

	ruleCount := 0
	var compileFailures []string
	for _, r := range dbRules {
		if r.Expression == "" {
			continue
		}
		fn, err := CompileCEL(r.Expression)
		if err != nil {
			// S-21: silently skipping a rule that fails to compile keeps the
			// previous compiled rule in place (last good set) but leaked no
			// signal — stale authorization persisted invisibly. Collect and
			// surface the failures.
			compileFailures = append(compileFailures, fmt.Sprintf("%s: %v", r.Name, err))
			continue
		}
		if s.live != nil {
			s.live.Set(r.Name, fn)
			ruleCount++
		}
	}
	if len(compileFailures) > 0 && s.logger != nil {
		s.logger.Error("policy reload: CEL rules failed to compile; keeping last good versions",
			zap.Int("failed", len(compileFailures)),
			zap.Strings("rules", compileFailures))
	}

	return document.New(&model.PolicyReloadResult{
		Operations: len(s.perm.ListCapabilities()),
		Rules:      ruleCount,
		Failed:     len(compileFailures),
	}), nil
}

// CreatePolicy creates a policy binding for an operation.
//
// @hestia.register(
//
//	name="system:policies:policy:create",
//	intent="create",
//	rule="root",
//	description="Create a policy binding",
//	resource_id="name",
//
// )
func (s *PoliciesService) CreatePolicy(ctx context.Context, msg abstract.Message, input *model.PolicyCreateInput) (*model.PolicyView, error) {
	operationName := input.Name
	body := input.Payload
	ruleName, _ := body["rule"].(string)

	rateLimit, _, err := parseRateLimit(body)
	if err != nil {
		return nil, err
	}
	throttle, _, err := parseThrottle(body)
	if err != nil {
		return nil, err
	}
	p := Policy{
		Operation: operationName,
		Rule:      ruleName,
		Enabled:   true,
		RateLimit: rateLimit,
		Throttle:  throttle,
	}
	created, err := s.model.CreatePolicy(ctx, p)
	if err != nil {
		return nil, err
	}
	v := PolicyToView(created)
	return document.New(&v), nil
}

// UpdatePolicy updates a policy binding — rule, enabled, rateLimit, throttle.
//
// @hestia.register(
//
//	name="system:policies:policy:update",
//	intent="update",
//	rule="root",
//	description="Update a policy — set rule, enabled, or both",
//	resource_id="name",
//
// )
func (s *PoliciesService) UpdatePolicy(ctx context.Context, msg abstract.Message, input *model.PolicyUpdateInput) (*model.PolicyView, error) {
	operationName := input.Name
	body := input.Payload

	var updated Policy
	var err error

	if _, ok := body["rule"]; ok {
		ruleName, _ := body["rule"].(string)
		updated, err = s.model.UpdatePolicyRule(ctx, operationName, ruleName)
		if err != nil {
			return nil, err
		}
	}
	if _, ok := body["enabled"]; ok {
		enabled, _ := body["enabled"].(bool)
		updated, err = s.model.SetPolicyEnabled(ctx, operationName, enabled)
		if err != nil {
			return nil, err
		}
	}

	update := Policy{}
	touched := false
	if rl, present, err := parseRateLimit(body); err != nil {
		return nil, err
	} else if present {
		update.RateLimit = rl
		touched = true
	}
	if th, present, err := parseThrottle(body); err != nil {
		return nil, err
	} else if present {
		update.Throttle = th
		touched = true
	}
	if touched {
		updated, err = s.model.UpdatePolicy(ctx, operationName, update)
		if err != nil {
			return nil, err
		}
	}

	if updated.ID == "" {
		updated, err = s.model.GetPolicyForOperation(ctx, operationName)
		if err != nil {
			return nil, err
		}
	}

	v := PolicyToView(updated)
	return document.New(&v), nil
}

// ListPolicies lists all policy bindings.
//
// @hestia.register(
//
//	name="system:policies:policy:list",
//	intent="read",
//	rule="root",
//	description="List all policy bindings",
//
// )
func (s *PoliciesService) ListPolicies(ctx context.Context, msg abstract.Message, input *model.PolicyListInput) (*model.PolicyListDocument, error) {
	policies, err := s.model.ListPolicies(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]model.PolicyView, len(policies))
	for i, p := range policies {
		items[i] = PolicyToView(p)
	}
	return document.New(&model.PolicyListDocument{Policies: items}), nil
}

// @note #policy-20261211-001 issue : Rate limits cannot be disabled or removed
// @status resolved
// @priority P2
// @see #policy-20261211-002
//
// parseRateLimit dropped any payload with `enabled: false`, and UpdatePolicy
// only wrote non-nil configs, so a stored rate limit could never be cleared or
// switched off through system:policies:policy:update — `enabled: false` was a
// silent no-op. Clients could only add one or edit the existing values; a
// "remove rate limit" control would lie.
//
// Resolved 2026-12-14: parseRateLimit now reports whether the key was present
// and maps JSON null or `enabled: false` to an explicit disabled config. That
// config is written through UpdatePolicy (zeroing the stored columns) and the
// read model/live lookup then exposes no rate limit. An object without
// `enabled` defaults to enabled so partial edits cannot silently disable the
// limiter. Covered by TestParseRateLimit and
// TestUpdatePolicyCanDisableRateLimit.
//
// parseRateLimit reads body's rate-limit config. The bool reports whether the
// caller supplied the key at all, so a present-but-disabled value is not
// mistaken for "leave unchanged" (the bug in #policy-20261211-001).
//
// A JSON null or `enabled: false` is an explicit disable: it returns a
// RateLimitPolicy with Enabled=false, which zeroes the stored rate columns and
// drops the config from the live lookup. An object without an `enabled` field
// defaults to enabled so a partial edit (for example only `capacity`) does not
// silently switch the limiter off. Non-object junk is ignored (present=false).
func parseRateLimit(body map[string]any) (*runtime.RateLimitPolicy, bool, error) {
	raw, ok := body["rateLimit"]
	if !ok {
		return nil, false, nil
	}
	if raw == nil {
		return &runtime.RateLimitPolicy{Enabled: false}, true, nil
	}
	r, ok := raw.(map[string]any)
	if !ok {
		return nil, false, nil
	}
	enabled := true
	if v, ok := r["enabled"]; ok {
		enabled, _ = v.(bool)
	}
	if !enabled {
		return &runtime.RateLimitPolicy{Enabled: false}, true, nil
	}
	identity := getString(r, "identity")
	if !runtime.IsValidMatchIdentity(identity) {
		return nil, true, common.NewSystemError("INVALID_RATE_IDENTITY", "unsupported rate limit identity").
			WithOperation("parseRateLimit").
			WithMessagef("identity %q must be one of user, ip, apikey, tenant, global", identity)
	}
	return &runtime.RateLimitPolicy{
		Enabled:  true,
		Identity: runtime.NormalizeMatchIdentity(identity),
		Capacity: int64(getFloat(r, "capacity")),
		Refill:   int64(getFloat(r, "refill")),
		Period:   int64(getFloat(r, "period")),
	}, true, nil
}

// @note #policy-20261211-002 observation : Throttle removal is expressed as a zero limit
// @status resolved
// @priority P3
// @see #policy-20261211-001
//
// Unlike rate limits, a throttle could be neutralised: parseThrottle always
// returned a config, so UpdatePolicy wrote `{ limit: 0, window: 0 }` and
// ThrottleDispatcher skips throttles with `Limit <= 0`. There was still no
// delete path — the stored row keeps the zero config — but re-enabling later
// works by writing a positive limit, which makes the off switch reversible.
//
// Resolved 2026-12-14 (as part of #policy-20261211-001): the update path now
// also accepts `throttle: null` as an explicit neutralise signal and reports
// key presence separately from "parsed nil", so the client's nullable type is
// honest. Covered by TestParseThrottle and
// TestUpdatePolicyCanNeutraliseThrottle.
//
// parseThrottle reads body's throttle config. Like parseRateLimit, the bool
// reports whether the key was supplied; a JSON null means "neutralise" and is
// written as a zero limit, which ThrottleDispatcher skips. The stored row is
// kept (no delete path), but re-enabling works by writing a positive limit.
func parseThrottle(body map[string]any) (*runtime.ThrottlePolicy, bool, error) {
	raw, ok := body["throttle"]
	if !ok {
		return nil, false, nil
	}
	if raw == nil {
		return &runtime.ThrottlePolicy{}, true, nil
	}
	t, ok := raw.(map[string]any)
	if !ok {
		return nil, false, nil
	}
	identity := getString(t, "identity")
	if !runtime.IsValidMatchIdentity(identity) {
		return nil, true, common.NewSystemError("INVALID_THROTTLE_IDENTITY", "unsupported throttle identity").
			WithOperation("parseThrottle").
			WithMessagef("identity %q must be one of user, ip, apikey, tenant, global", identity)
	}
	tp := &runtime.ThrottlePolicy{
		Limit:    int64(getFloat(t, "limit")),
		Window:   int64(getFloat(t, "window")),
		Identity: runtime.NormalizeMatchIdentity(identity),
	}
	if actionRaw, ok := t["action"].(map[string]any); ok {
		tp.Action = &runtime.ThrottleActionPolicy{
			Message: getString(actionRaw, "message"),
			Input:   getMap(actionRaw, "input"),
		}
	}
	return tp, true, nil
}

func getString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func getFloat(m map[string]any, key string) float64 {
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

func getMap(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}
