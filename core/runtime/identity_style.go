package runtime

import "github.com/asaidimu/hestia/core/abstract"

// IdentityStyle is the host-declared identity usage style. It lives in abstract
// so runtime (chain composition) and system options can share it without an
// import cycle.
type IdentityStyle = abstract.IdentityStyle

const (
	IdentityStyleRemote      = abstract.IdentityStyleRemote
	IdentityStyleLocalOpen   = abstract.IdentityStyleLocalOpen
	IdentityStyleLocalAuth   = abstract.IdentityStyleLocalAuth
	IdentityStyleLocalSwitch = abstract.IdentityStyleLocalSwitch
)

// ParseIdentityStyle is a convenience wrapper around abstract.ParseIdentityStyle.
func ParseIdentityStyle(value string) (IdentityStyle, error) {
	return abstract.ParseIdentityStyle(value)
}

// EffectiveIdentityStyle resolves an unspecified style from the run mode.
func EffectiveIdentityStyle(style IdentityStyle, mode RunMode) IdentityStyle {
	return style.Effective(mode)
}
