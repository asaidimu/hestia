# Dead session cookie blocks re-login

## Context

A session cookie that fails `ValidateSession` with `TOKEN_REVOKED` (abrupt
process kill with an in-memory `SessionStore`, desktop restart, logout
elsewhere, expired/revoked store record) was intentionally left in place by
`authMiddleware` to protect multi-tab rotation. But the middleware still
returned 401 before the login handler ran, so the browser could not establish
a new session while still sending the old cookie. Users were locked out until
they manually cleared cookies.

DevNotes issue: `#auth-20270101-001` in
`core/interface/http/middleware.go`.

## Tasks

- [*] For unauthenticated credential-entry operations (`authLimitedOps`:
  `system:auth:session:create`, `system:auth:token:elevate`,
  `system:auth:password:confirm`), ignore a `TOKEN_REVOKED` session cookie and
  continue through `authMiddleware` as anonymous so the handler can run.
- [*] Leave the revoked cookie intact on that path for multi-tab rotation
  safety; a successful login overwrites it via `attachCookieToResponse`.
- [*] Keep non-revoked failures clearing/rejecting and keep `TOKEN_REVOKED`
  failing closed on all non-entry operations.
- [*] Add middleware tests covering both message-name and route-pattern
  operations, non-revoked bypass attempts, and protected operations.

## Verification

- `go test ./core/interface/http/... ./core/system/auth/... -count=1` passes.
- `devnotes check core/interface/http/middleware.go` passes.
