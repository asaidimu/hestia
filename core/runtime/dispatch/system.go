package dispatch

import (
	"github.com/asaidimu/hestia/core/abstract"
	"go.uber.org/zap"
)

type SystemOptions struct {
	OnBootstrapped func()
	OnReset        func()

	// RunMode selects the canonical dispatcher chain. Empty means remote.
	RunMode abstract.RunMode

	// IdentityStyle selects the local identity posture. Empty is resolved from
	// RunMode by the system module (local -> local_open).
	IdentityStyle abstract.IdentityStyle

	// LocalUserID is the declared identity for local/desktop mode. The system
	// module falls back to the seeded admin ID when this is empty. It is only
	// injected implicitly for the local_open style.
	LocalUserID string

	// OnRestartRequired interprets runtime.ErrRestartRequired outcomes from
	// the dispatch chain and the update apply path (audit A-15). The stock
	// host exits cleanly so its supervisor restarts the process; embedded
	// hosts may schedule their own restart or defer it. When nil, the chain
	// has no restart observer and restart-required outcomes surface to the
	// client as 503 RESTART_REQUIRED without any process termination.
	Logger            *zap.Logger
	AdminEmail        string
	AdminPassword     string
	ForceBootstrapped bool

	DispatcherChainFunc func(chain abstract.ChainEditor)

	OnRestartRequired func(error)
}
