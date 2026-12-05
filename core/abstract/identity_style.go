package abstract

import (
	"strings"

	"github.com/asaidimu/go-anansi/v8/core/common"
)

// IdentityStyle is the host-declared identity usage style for an application.
//
// RunMode still selects the dispatcher-chain posture (remote vs local).
// IdentityStyle decides how identity is selected inside that posture: whether
// local mode injects a declared single-user identity, requires a validated
// session, or supports deliberate user switching on one terminal.
//
// The zero value means unspecified. It is resolved from RunMode by Effective:
// remote processes become IdentityStyleRemote, local/desktop processes become
// IdentityStyleLocalOpen. That keeps existing local apps backward compatible.
type IdentityStyle string

const (
	// IdentityStyleRemote is a server/client app with the full security chain.
	IdentityStyleRemote IdentityStyle = "remote"
	// IdentityStyleLocalOpen is an authless single-user desktop app. Local mode
	// injects the declared local identity for messages without claims.
	IdentityStyleLocalOpen IdentityStyle = "local_open"
	// IdentityStyleLocalAuth is a local app with real login. Ordinary messages
	// require validated session claims; there is no implicit local identity.
	IdentityStyleLocalAuth IdentityStyle = "local_auth"
	// IdentityStyleLocalSwitch is a local, single-terminal app with deliberate
	// user switching (for example teller shifts on a POS).
	IdentityStyleLocalSwitch IdentityStyle = "local_switch"
)

func (s IdentityStyle) String() string {
	if s == "" {
		return string(IdentityStyleRemote)
	}
	return string(s)
}

// Normalize resolves the unspecified style to a concrete value. Without a run
// mode, unspecified means remote (the secure default).
func (s IdentityStyle) Normalize() IdentityStyle {
	if s == "" {
		return IdentityStyleRemote
	}
	return s
}

// Effective resolves the unspecified style from the selected run mode.
func (s IdentityStyle) Effective(mode RunMode) IdentityStyle {
	if s != "" {
		return s
	}
	if mode.IsLocal() {
		return IdentityStyleLocalOpen
	}
	return IdentityStyleRemote
}

// ImpliedRunMode returns the chain posture required by an explicit style. The
// zero value means the style does not imply a mode (it was left unspecified).
func (s IdentityStyle) ImpliedRunMode() RunMode {
	switch s {
	case "":
		// Unspecified: let the run mode select the effective style.
		return ""
	case IdentityStyleRemote:
		return RunModeRemote
	case IdentityStyleLocalOpen, IdentityStyleLocalAuth, IdentityStyleLocalSwitch:
		return RunModeLocal
	default:
		return ""
	}
}

// IsLocal reports whether the style is one of the local/desktop styles.
func (s IdentityStyle) IsLocal() bool {
	switch s.Normalize() {
	case IdentityStyleLocalOpen, IdentityStyleLocalAuth, IdentityStyleLocalSwitch:
		return true
	default:
		return false
	}
}

// IsRemote reports whether the style uses the full remote security chain.
func (s IdentityStyle) IsRemote() bool { return s.Normalize() == IdentityStyleRemote }

// AllowsImplicitIdentity reports whether local mode may inject the declared
// local identity for messages that have no claims.
func (s IdentityStyle) AllowsImplicitIdentity() bool {
	return s.Normalize() == IdentityStyleLocalOpen
}

// RequiresSession reports whether local mode must reject ordinary messages
// that do not carry validated session claims.
func (s IdentityStyle) RequiresSession() bool {
	switch s.Normalize() {
	case IdentityStyleLocalAuth, IdentityStyleLocalSwitch:
		return true
	default:
		return false
	}
}

// RequiresLogin reports whether the client should expect a login step.
func (s IdentityStyle) RequiresLogin() bool {
	return s.Normalize() != IdentityStyleLocalOpen
}

// AllowsUserSwitch reports whether the host should expose a SwitchUser method.
func (s IdentityStyle) AllowsUserSwitch() bool {
	return s.Normalize() == IdentityStyleLocalSwitch
}

// Validate rejects unknown styles. Empty is valid and means remote unless a
// local run mode makes Effective resolve it to local_open.
func (s IdentityStyle) Validate() error {
	switch s.Normalize() {
	case IdentityStyleRemote, IdentityStyleLocalOpen, IdentityStyleLocalAuth, IdentityStyleLocalSwitch:
		return nil
	default:
		return common.NewSystemError("ERR_INVALID_IDENTITY_STYLE", "invalid identity style").
			WithMessagef("identity style %q is not supported; expected %q, %q, %q or %q",
				s, IdentityStyleRemote, IdentityStyleLocalOpen, IdentityStyleLocalAuth, IdentityStyleLocalSwitch)
	}
}

// ValidateForMode rejects a style/run-mode mismatch after Effective resolution.
func (s IdentityStyle) ValidateForMode(mode RunMode) error {
	effective := s.Effective(mode)
	if err := effective.Validate(); err != nil {
		return err
	}
	if effective.IsLocal() != mode.IsLocal() {
		return common.NewSystemError("ERR_INVALID_IDENTITY_STYLE", "identity style is incompatible with run mode").
			WithMessagef("identity style %q requires %s run mode, but %s was configured",
				effective, impliedRunModeWord(effective.IsLocal()), runModeWord(mode.IsLocal()))
	}
	return nil
}

func impliedRunModeWord(local bool) string {
	if local {
		return "local"
	}
	return "remote"
}

func runModeWord(local bool) string {
	if local {
		return "local"
	}
	return "remote"
}

// ParseIdentityStyle parses a case-insensitive style from configuration,
// env vars or CLI flags. Hyphens and spaces are accepted as aliases for the
// canonical underscore spelling.
func ParseIdentityStyle(value string) (IdentityStyle, error) {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		return IdentityStyleRemote, nil
	}
	v = strings.ReplaceAll(v, "-", "_")
	v = strings.ReplaceAll(v, " ", "_")

	switch v {
	case "localopen", "open":
		v = string(IdentityStyleLocalOpen)
	case "localauth", "auth":
		v = string(IdentityStyleLocalAuth)
	case "localswitch", "switch":
		v = string(IdentityStyleLocalSwitch)
	}

	style := IdentityStyle(v)
	if err := style.Validate(); err != nil {
		return "", err
	}
	return style, nil
}
