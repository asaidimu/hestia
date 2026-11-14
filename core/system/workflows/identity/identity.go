// Package identity implements the workflow principal model for the secure
// workflow runtime (spec §3.3): tiers, capability manifests, principal status
// lifecycle, IAM projection, and registration validation.
package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

// Tier is the workflow privilege tier (spec §3.7): T0 orchestration/shared,
// T1 scoped data/shared, T2 privileged/reserved, T3 system/isolated. Tier is
// derived from the manifest's capability tokens by the registration validator
// — authors never choose it.
type Tier string

const (
	TierT0 Tier = "T0"
	TierT1 Tier = "T1"
	TierT2 Tier = "T2"
	TierT3 Tier = "T3"
)

// Ranks returns the numeric rank of the tier (higher = more privileged).
func (t Tier) Rank() int {
	switch t {
	case TierT3:
		return 3
	case TierT2:
		return 2
	case TierT1:
		return 1
	default:
		return 0
	}
}

// Max returns the higher-ranking tier.
func Max(a, b Tier) Tier {
	if a.Rank() >= b.Rank() {
		return a
	}
	return b
}

// ParseTier parses a stored tier string; unknown/empty values are T0 (the
// least-privileged default — fail closed).
func ParseTier(s string) Tier {
	switch Tier(s) {
	case TierT1:
		return TierT1
	case TierT2:
		return TierT2
	case TierT3:
		return TierT3
	default:
		return TierT0
	}
}

// PrincipalStatus is the durable lifecycle status of a workflow principal.
type PrincipalStatus string

const (
	StatusPendingApproval PrincipalStatus = "pending_approval"
	StatusActive          PrincipalStatus = "active"
	StatusSuspended       PrincipalStatus = "suspended"
	StatusRevoked         PrincipalStatus = "revoked"
	StatusRejected        PrincipalStatus = "rejected"
)

// CanTransition reports whether a status change is legal. Revocation and
// rejection are terminal; only active principals can be suspended or revoked.
func CanTransition(from, to PrincipalStatus) bool {
	switch from {
	case StatusPendingApproval:
		return to == StatusActive || to == StatusRejected || to == StatusRevoked
	case StatusActive:
		return to == StatusSuspended || to == StatusRevoked
	case StatusSuspended:
		return to == StatusActive || to == StatusRevoked
	default: // revoked / rejected are terminal
		return false
	}
}

// Capability is one manifest entry: an opaque registry token. Collection and
// message names are never accepted from workflow authors (spec §3.3) — the
// registry resolves the token to a platform-owned resource.
type Capability struct {
	Token string `json:"token"`
}

// Manifest is the versioned capability set of a workflow definition.
type Manifest struct {
	DefinitionID string       `json:"definition_id"`
	Version      int          `json:"version"`
	Tier         Tier         `json:"tier"`
	Capabilities []Capability `json:"capabilities"`
}

// NewManifest builds a manifest from raw stored capability rows
// ([{"token": "..."}] or plain strings) and derives the tier as the maximum
// MinTier across resolvable tokens.
func NewManifest(definitionID string, version int, rows []any, minTierFor func(token string) (Tier, error)) (*Manifest, error) {
	m := &Manifest{DefinitionID: definitionID, Version: version, Tier: TierT0}
	for _, row := range rows {
		token := ""
		switch v := row.(type) {
		case string:
			token = v
		case map[string]any:
			if s, ok := v["token"].(string); ok {
				token = s
			}
		}
		if token == "" {
			return nil, fmt.Errorf("capability row %d has no token", len(m.Capabilities))
		}
		m.Capabilities = append(m.Capabilities, Capability{Token: token})
		if minTierFor != nil {
			t, err := minTierFor(token)
			if err != nil {
				return nil, err
			}
			m.Tier = Max(m.Tier, t)
		}
	}
	return m, nil
}

// Tokens lists the capability tokens (deduplicated, sorted — the hash and the
// effective-capability intersection must be order-stable).
func (m *Manifest) Tokens() []string {
	set := map[string]struct{}{}
	for _, c := range m.Capabilities {
		set[c.Token] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Allows reports whether the manifest grants the given token.
func (m *Manifest) Allows(token string) bool {
	for _, c := range m.Capabilities {
		if c.Token == token {
			return true
		}
	}
	return false
}

// Hash returns the stable SHA-256 hex digest of the manifest content. Approval
// snapshots and resume re-validation compare this hash — any manifest change
// (token add/remove) produces a different hash and requires re-approval.
func (m *Manifest) Hash() string {
	tokens := m.Tokens()
	payload := struct {
		DefinitionID string   `json:"definition_id"`
		Version      int      `json:"version"`
		Tier         Tier     `json:"tier"`
		Tokens       []string `json:"tokens"`
	}{m.DefinitionID, m.Version, m.Tier, tokens}
	b, err := json.Marshal(payload)
	if err != nil {
		// Marshal of a struct with plain fields cannot fail; kept for safety.
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// EffectiveCaps computes the intersection the runtime enforces:
//   - client credentials (cron/internal): manifest ∩ workflow grants
//   - on-behalf-of: manifest ∩ workflow grants ∩ invoker grants
//
// The dispatch chain inherits the caller's effective caps as an upper bound —
// the interceptor passes its already-intersected set down, so nesting can only
// narrow. Grants are sets of tokens (opaque, registry-resolved).
func EffectiveCaps(manifest []string, grants []string, invokerGrants []string) []string {
	grantSet := map[string]struct{}{}
	for _, g := range grants {
		grantSet[g] = struct{}{}
	}
	intersect := func(set map[string]struct{}) []string {
		out := make([]string, 0, len(manifest))
		for _, t := range manifest {
			if _, ok := set[t]; ok {
				out = append(out, t)
			}
		}
		sort.Strings(out)
		return out
	}
	if invokerGrants == nil {
		return intersect(grantSet)
	}
	invokerSet := map[string]struct{}{}
	for _, g := range invokerGrants {
		invokerSet[g] = struct{}{}
	}
	both := map[string]struct{}{}
	for t := range grantSet {
		if _, ok := invokerSet[t]; ok {
			both[t] = struct{}{}
		}
	}
	return intersect(both)
}
