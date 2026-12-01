package runtime

import "github.com/asaidimu/hestia/core/abstract"

// RunMode is the dispatcher-chain security posture. It is defined in abstract
// so runtime and runtime/dispatch can share it without an import cycle.
type RunMode = abstract.RunMode

const (
	RunModeRemote = abstract.RunModeRemote
	RunModeLocal  = abstract.RunModeLocal
)

// ParseRunMode is a convenience wrapper around abstract.ParseRunMode.
func ParseRunMode(value string) (RunMode, error) { return abstract.ParseRunMode(value) }
