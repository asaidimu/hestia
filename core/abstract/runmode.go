package abstract

import (
	"strings"

	"github.com/asaidimu/go-anansi/v8/core/common"
)

// RunMode selects the dispatcher-chain security posture for a Hestia process.
//
// Remote is the zero value and the default: forgetting to choose a mode can
// never silently downgrade a network-exposed deployment. Local is an explicit
// opt-in for single-user desktop/embedded apps, where server-only links such as
// authorization, rate limiting, and throttling are redundant.
//
// The type lives in abstract because both core/runtime (chain composition) and
// core/runtime/dispatch (system options) need it without forming an import
// cycle. RunMode selects the chain; IdentityStyle selects how identity is used
// inside the local chain.
type RunMode string

const (
	RunModeRemote RunMode = "remote"
	RunModeLocal  RunMode = "local"
)

// String returns the configured mode, normalizing the empty value to remote.
func (m RunMode) String() string {
	if m == "" {
		return string(RunModeRemote)
	}
	return string(m)
}

// Effective returns the mode that is actually in force.
func (m RunMode) Effective() RunMode {
	if m == "" {
		return RunModeRemote
	}
	return m
}

// IsLocal reports whether this mode uses the local/desktop chain.
func (m RunMode) IsLocal() bool { return m.Effective() == RunModeLocal }

// Validate rejects unknown modes. An empty mode is valid and means remote.
func (m RunMode) Validate() error {
	switch m.Effective() {
	case RunModeRemote, RunModeLocal:
		return nil
	default:
		return common.NewSystemError("ERR_INVALID_RUN_MODE", "invalid run mode").
			WithMessagef("run mode %q is not supported; expected %q or %q", m, RunModeRemote, RunModeLocal)
	}
}

// ParseRunMode parses a case-insensitive run mode from configuration or CLI.
func ParseRunMode(value string) (RunMode, error) {
	mode := RunMode(strings.ToLower(strings.TrimSpace(value)))
	if mode == "" {
		return RunModeRemote, nil
	}
	if err := mode.Validate(); err != nil {
		return "", err
	}
	return mode.Effective(), nil
}
