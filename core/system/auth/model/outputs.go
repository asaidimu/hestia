// @note #cruft-20260821-014 observation : Canonical output types for auth
// @status resolved
// @priority low
// @tags #cruft #note
// @see #cruft-20260821-002
// Duplicate auth/outputs.go deleted. auth/model/outputs.go is now the sole source.
//
// This is the canonical location for auth output types. The duplicate
// definitions in auth/outputs.go should be deleted (see #cruft-20260821-002).
// The generated registrations and service methods import from this package.
package model

import (
	"github.com/asaidimu/go-anansi/v8/core/document"
)

// LoginDocumentView is the wire shape of a login response document. The token
// itself is carried in the session cookie, so only the user and the absolute
// session expiry are emitted here.
type LoginDocumentView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Token                  string         `anansi:"token"`
	User                   map[string]any `anansi:"user,omitempty"`
	ExpiresAt              int64          `anansi:"expires_at,omitempty"`
}

// LoginOutput declares the login response schema.
type LoginOutput struct {
	Document LoginDocumentView `anansi:"document"`
}

// SessionDocumentView is the wire shape of the current-session response. It
// mirrors the login response minus the token, which never leaves the HttpOnly
// cookie, so a fresh tab can restore the UI from an existing session.
type SessionDocumentView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	User                   map[string]any `anansi:"user,omitempty"`
	ExpiresAt              int64          `anansi:"expires_at,omitempty"`
}

// SessionOutput declares the current-session response schema.
type SessionOutput struct {
	Document SessionDocumentView `anansi:"document"`
}

// SessionSummary is one entry in a session list response.
type SessionSummary struct {
	SessionID   string `anansi:"session_id"`
	IssuedAt    int64  `anansi:"issued_at"`
	ExpiresAt   int64  `anansi:"expires_at"`
	LastSeenAt  int64  `anansi:"last_seen_at"`
	IP          string `anansi:"ip,omitempty"`
	UserAgent   string `anansi:"user_agent,omitempty"`
	DeviceLabel string `anansi:"device_label,omitempty"`
	Current     bool   `anansi:"current"`
}

// SessionListDocumentView is the wire shape of the list-sessions response.
type SessionListDocumentView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Sessions               []SessionSummary `anansi:"sessions"`
}

// SessionListOutput declares the list-sessions response schema.
type SessionListOutput struct {
	Document SessionListDocumentView `anansi:"document"`
}

// MessageOutput declares a simple status message response.
type MessageOutput struct {
	Message string `anansi:"message"`
}

// ElevateDocumentView is the wire shape of a privilege elevation response.
type ElevateDocumentView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Key                    string `anansi:"key"`
}

// ElevateOutput declares the elevation response schema.
type ElevateOutput struct {
	Document ElevateDocumentView `anansi:"document"`
}

// ClaimsDocumentView is the wire shape of a validated session token's claims.
type ClaimsDocumentView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	UserID                 string `anansi:"user_id"`
	SessionID              string `anansi:"session_id"`
	IssuedAt               int64  `anansi:"issued_at"`
	ExpiresAt              int64  `anansi:"expires_at"`
	CreatedAt              int64  `anansi:"created_at"`
}

// APIKeyClaimsView is the wire shape of a validated API key's claims.
type APIKeyClaimsView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	UserID                 string   `anansi:"user_id"`
	Email                  string   `anansi:"email"`
	Permissions            []string `anansi:"permissions"`
	TokenType              string   `anansi:"token_type"`
	TokenID                string   `anansi:"token_id,omitempty"`
	ExpiresAt              int64    `anansi:"expires_at,omitempty"`
	APIKeyID               string   `anansi:"api_key_id,omitempty"`
	APIKeyRPM              int64    `anansi:"api_key_rpm,omitempty"`
	APIKeyRPH              int64    `anansi:"api_key_rph,omitempty"`
}

// ClaimsOutput declares the claims response schema.
type ClaimsOutput struct {
	Document ClaimsDocumentView `anansi:"document"`
}
