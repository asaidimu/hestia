package model

import (
	"fmt"

	"github.com/asaidimu/go-anansi/v8/core/common"
)

// ValidateLimits rejects nonsensical per-key quotas. Zero (or an absent field)
// means unlimited, so only negative values are invalid. Enforcement lives in
// the runtime RateLimitDispatcher, which buckets the rpm/rph fixed windows per
// key id.
func ValidateLimits(l *Limits) error {
	if l == nil {
		return nil
	}
	if l.Rpm != nil && *l.Rpm < 0 {
		return common.NewSystemError("INVALID_API_KEY_LIMITS", "api key rpm must not be negative").
			WithOperation("ValidateLimits").
			WithIssue(common.Issue{Message: fmt.Sprintf("rpm=%d", *l.Rpm)})
	}
	if l.Rph != nil && *l.Rph < 0 {
		return common.NewSystemError("INVALID_API_KEY_LIMITS", "api key rph must not be negative").
			WithOperation("ValidateLimits").
			WithIssue(common.Issue{Message: fmt.Sprintf("rph=%d", *l.Rph)})
	}
	return nil
}
