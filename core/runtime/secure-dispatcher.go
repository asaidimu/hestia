// @note #arch-20260821-003 issue : Duplicated identity property extraction pattern
// @status resolved
// @priority high
// @tags #arch #duplication
// Fixed: created runtime/identity.go with GetIdentityProperty[T], GetUserID, GetTokenID, IsAnonymous, GetIdentityProperties. Updated all 5 call sites.
//
// The pattern `ident.Properties.(map[string]any)` followed by key extraction
// appears in 8+ places across 5 files:
//
// 1. secure-dispatcher.go:66,127
// 2. rate-limit.go:132,145
// 3. throttle.go:46
// 4. access-log-dispatcher.go:89
// 5. core/interface/http/middleware.go:144
//
// This is a mechanical pattern that should be a shared helper. The existing
// devnotes #review-20260821-006 and #review-20260821-007 call for a helper
// like `GetIdentityProperty[T](ctx, key)` or a typed `IdentityProperties` struct.
//
// Resolution: Create a `runtime/identity` helper package with generic functions
// like `GetProperty[T](ctx, key) (T, bool)` to eliminate all copies.
package runtime

import (
	"context"
	"slices"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-iam/v2/iam"

	"github.com/asaidimu/hestia/core/abstract"
)

func stringSlice(v any) ([]string, bool) {
	switch s := v.(type) {
	case []string:
		return s, true
	case []any:
		out := make([]string, 0, len(s))
		for _, e := range s {
			if str, ok := e.(string); ok {
				out = append(out, str)
			}
		}
		return out, true
	}
	return nil, false
}

type SecureDispatcher struct {
	next    abstract.Dispatcher
	permMgr PermissionManager
	ac      iam.AccessController
}

func NewSecureDispatcher(next abstract.Dispatcher, permMgr PermissionManager, ac iam.AccessController) *SecureDispatcher {
	return &SecureDispatcher{next: next, permMgr: permMgr, ac: ac}
}

func (d *SecureDispatcher) Wrap(next abstract.Dispatcher) abstract.Dispatcher {
	return &SecureDispatcher{next: next, permMgr: d.permMgr, ac: d.ac}
}

// @note #review-20260821-006 issue : Deeply nested identity property access
// @status resolved
// @priority medium
// @tags #review #security
// The code accesses iam.Identity.Properties through multiple nested type assertions
// (ident.Properties.(map[string]any) then props["operations"]). This pattern is
// repeated in several places (rate-limit.go, throttle.go, access-log-dispatcher.go).
// Fixed: replaced deeply nested identity access with GetIdentityProperty[T] helper calls.
//
// Consider extracting a helper function like `GetIdentityProperty[T](ctx, key)` or
// defining a typed IdentityProperties struct to reduce duplication and improve type safety.
func (d *SecureDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
	if !IsSystemIdentity(msg.Context()) {
		// API key operation-name gate: if the IAM identity carries an
		// "operations" property (set by ContextWithClaims for API key
		// auth), only named operations are permitted. A nil/missing
		// property means "allow all" (backward-compatible with keys
		// created before this feature).

		// @note #83l69u todo : Investigate other methods of identification
		// @priority medium
		//
		// We need to investiagate other auth methods such as a list of trusted domains so that external events such as
		// Webhooks can be processed without requiring API Keys
		// S-20: fetch as any — the property is stored as []string by
		// ContextWithClaims and as []any by some producers, and asserting
		// []any directly failed the type check for the former, silently
		// skipping the gate (allow-all) for exactly the scoped keys it
		// exists to constrain. A present-but-unparseable property now denies
		// instead of allowing.
		if raw, ok := GetIdentityProperty[any](msg.Context(), "operations"); ok {
			strOps, parseable := stringSlice(raw)
			if !parseable {
				return ErrAccessDenied.WithIssues(common.Issues{
					common.Issue{
						Message: "API key allowlist is malformed; access denied",
						Path:    msg.Name(),
					},
				})
			}
			if !slices.Contains(strOps, msg.Name()) {
				return ErrAccessDenied.WithIssues(common.Issues{
					common.Issue{
						Message: "operation not in API key allowlist",
						Path:    msg.Name(),
					},
				})
			}
		}

		ruleKey, enabled, err := d.permMgr.Resolve(msg)
		if err != nil {
			return err
		}

		if !enabled {
			if isAnonymous(msg.Context()) {
				return ErrAuthRequired
			}
			return ErrAccessDenied.WithIssues(common.Issues{
				common.Issue{
					Message: "policy disabled",
					Path:    msg.Name(),
				},
			})
		}
		var resource any
		if ex, ok := msg.(abstract.ResourceContextExtractor); ok {
			resource = ex.ResourceContext()
		}

		can := d.ac.Can(msg.Context(), ruleKey, resource, nil)
		if !can {
			if isAnonymous(msg.Context()) {
				return ErrAuthRequired
			}
			return ErrAccessDenied.WithIssues(common.Issues{
				common.Issue{
					Message: ruleKey,
					Path:    msg.Name(),
				},
			})
		}
	}
	return d.next.Send(ctx, msg, onComplete)
}

// @note #review-20260821-007 issue : Duplicate identity property extraction
// @status resolved
// @priority medium
// @tags #review #consolidation
// isAnonymous extracts user_id from iam.Identity.Properties using the same
// nested type assertion pattern found in extractUserID (rate-limit.go),
// extractAPIKeyID (rate-limit.go), and deriveActorType (access-log-dispatcher.go).
// Fixed: consolidated duplicate identity extraction into GetUserID, GetTokenID helpers in runtime/identity.go.
//
// Consider consolidating these into a single helper function in a shared package
// (e.g., runtime/identity) to reduce duplication and ensure consistent behavior.
func isAnonymous(ctx context.Context) bool {
	return IsAnonymous(ctx)
}

var _ abstract.Dispatcher = (*SecureDispatcher)(nil)
