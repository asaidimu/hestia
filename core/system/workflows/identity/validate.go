package identity

import (
	"fmt"
	"sort"
	"strings"
)

// ValidatorOutcome is the result of validating a registration request.
type ValidatorOutcome struct {
	Manifest *Manifest
	Tier     Tier
	// AutoApprove is true when policy allows T0/T1 registrations to go active
	// without an operator decision (spec §3.5).
	AutoApprove bool
}

// ValidationRules carries the inputs registration validation needs.
type ValidationRules struct {
	// Operator is true when the caller may register T3 manifests (root-only).
	Operator bool
	// AutoApproveMaxTier is the highest tier that skips operator approval.
	AutoApproveMaxTier Tier
	// AuthorCan reports whether the definition author holds the given token
	// (author grants — you cannot manifest capabilities you do not have).
	AuthorCan func(token string) bool
	// MinTier resolves a token's minimum tier through the registry.
	MinTier func(token string) (Tier, error)
	// TenantID is the caller's tenant scope; workflows are tenant-scoped
	// principals (spec §3.3).
	TenantID string
}

// ValidateRegistration validates a manifest against the registry and policy:
// token existence, tenant scope, derived tier, author grants, and the T3
// operator-only rule. Every token must resolve; unknown tokens fail closed.
func ValidateRegistration(definitionID, tenantID string, capRows []any, rules ValidationRules) (*ValidatorOutcome, error) {
	if rules.MinTier == nil {
		return nil, fmt.Errorf("registry tier resolver is required")
	}
	manifest, err := NewManifest(definitionID, 1, capRows, rules.MinTier)
	if err != nil {
		return nil, err
	}

	// Tenant scope: a manifest for another tenant is rejected outright.
	if rules.TenantID != "" && tenantID != "" && tenantID != rules.TenantID {
		return nil, fmt.Errorf("manifest tenant %q does not match caller tenant %q", tenantID, rules.TenantID)
	}

	// Author grants: the author must hold every capability they manifest.
	if rules.AuthorCan != nil {
		for _, token := range manifest.Tokens() {
			if !rules.AuthorCan(token) {
				return nil, fmt.Errorf("author does not hold capability %q", token)
			}
		}
	}

	// T3 manifests are only resolvable for operator-approved registrations.
	if manifest.Tier == TierT3 && !rules.Operator {
		return nil, fmt.Errorf("tier T3 manifests require an operator (root)")
	}

	auto := manifest.Tier.Rank() <= rules.AutoApproveMaxTier.Rank()
	return &ValidatorOutcome{Manifest: manifest, Tier: manifest.Tier, AutoApprove: auto}, nil
}

// SortStable returns the capability tokens sorted (deterministic ordering for
// hash comparison and IAM projection).
func SortStable(tokens []string) []string {
	out := append([]string(nil), tokens...)
	sort.Strings(out)
	return out
}

// SanitizeToken rejects tokens that look like raw resources: collection names
// (leading underscore), message names (colons), or anything with whitespace —
// capability tokens are opaque identifiers, never resources (spec §3.6).
func SanitizeToken(token string) error {
	if token == "" {
		return fmt.Errorf("capability token is empty")
	}
	if strings.HasPrefix(token, "_") {
		return fmt.Errorf("capability token %q looks like a raw collection name; tokens are opaque registry identifiers", token)
	}
	if strings.ContainsAny(token, ": \t\n") {
		return fmt.Errorf("capability token %q contains forbidden characters (raw message/collection names are not capabilities)", token)
	}
	return nil
}
