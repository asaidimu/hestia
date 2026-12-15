package policies

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/common"

	"github.com/asaidimu/hestia/core/runtime"
)

// SeedPolicies seeds the initial set of rules and policies.
// Idempotent — existing records are left unchanged.
func SeedPolicies(ctx context.Context, policyModel *PolicyModel, initialPolicies []Policy) error {
	rules, err := policyModel.ListRules(ctx)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("SeedPolicies").WithMessage("check existing rules failed")
	}

	existingRules := make(map[string]bool, len(rules))
	for _, r := range rules {
		existingRules[r.Name] = true
	}
	for _, rule := range DefaultRules() {
		if existingRules[rule.Name] {
			continue
		}
		rule.Protected = true
		if _, err := policyModel.CreateRule(ctx, rule); err != nil {
			return common.SystemErrorFrom(err).WithOperation("SeedPolicies").WithPath(rule.Name).WithMessage("seed rule failed")
		}
	}

	for _, policy := range initialPolicies {
		existing, err := policyModel.GetPolicyForOperation(ctx, policy.Operation)
		if err == nil && existing.Operation != "" {
			continue
		}
		policy.Protected = true
		if _, err := policyModel.CreatePolicy(ctx, policy); err != nil {
			return common.SystemErrorFrom(err).WithOperation("SeedPolicies").WithPath(policy.Operation).WithMessage("seed policy failed")
		}
	}

	// Legacy throttle rows predate the actor dimension, so their identity is
	// empty (which now means global). Default them to the source IP so a
	// per-operation throttle cannot become a single system-wide bucket. Rows
	// that already carry an identity are left untouched, preserving operator
	// choices including an explicit "global".
	return backfillThrottleIdentity(ctx, policyModel)
}

func backfillThrottleIdentity(ctx context.Context, policyModel *PolicyModel) error {
	policies, err := policyModel.ListPolicies(ctx)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("SeedPolicies").WithMessage("list policies for throttle identity backfill failed")
	}
	for _, p := range policies {
		if p.Throttle == nil || p.Throttle.Identity != "" {
			continue
		}
		throttle := *p.Throttle
		throttle.Identity = string(runtime.MatchIdentityIP)
		if _, err := policyModel.UpdatePolicy(ctx, p.Operation, Policy{Throttle: &throttle}); err != nil {
			return common.SystemErrorFrom(err).WithOperation("SeedPolicies").WithPath(p.Operation).WithMessage("backfill throttle identity failed")
		}
	}
	return nil
}
