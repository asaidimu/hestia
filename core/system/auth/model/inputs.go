// @note #cruft-20260821-013 observation : Canonical input types for auth
// @status resolved
// @priority low
// @tags #cruft #note
// @see #cruft-20260821-001
// Duplicate auth/inputs.go deleted. auth/model/inputs.go is now the sole source.
//
// This is the canonical location for auth input types. The duplicate
// definitions in auth/inputs.go should be deleted (see #cruft-20260821-001).
// The generated registrations and service methods import from this package.
package model

type LoginInput struct {
	Email    string `input:"payload.email"`
	Password string `input:"payload.password"`
}

type DeleteSessionInput struct{}

// RevokeSessionInput identifies a single session to revoke.
type RevokeSessionInput struct {
	SessionID string `input:"payload.session_id"`
}

type PasswordResetInput struct {
	Email string `input:"payload.email"`
}

type PasswordConfirmInput struct {
	Token    string `input:"payload.token"`
	Password string `input:"payload.password"`
}

type BootstrapPasswordInput struct {
	Email    string `input:"payload.email"`
	Password string `input:"payload.password"`
}

type ElevateInput struct {
	Email    string `input:"payload.email"`
	Password string `input:"payload.password"`
}
