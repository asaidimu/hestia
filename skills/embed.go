// Package skills exposes hestia's bundled agent skill so `hestia init` and
// `hestia agents` can install it alongside anansi's.
//
// The skill assets (SKILL.md, references/) are embedded into the binary so
// installs need no copy step or network access. embed.go itself is not part
// of the embedded tree.
package skills

import "embed"

// FS holds the hestia skill assets installed by `hestia init` and
// `hestia agents`.
//
//go:embed SKILL.md references
var FS embed.FS
