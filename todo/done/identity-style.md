# Wails/Hestia identity styles

## Context

The Wails adapter previously had one implicit identity in local mode:
`LocalIdentityDispatcher` injected the declared `LocalUserID` whenever a message
had no claims. That is correct for an authless desktop app (music player), but
the same mechanism would silently continue as the seeded admin for apps with
real login (diary) or teller shifting on one POS terminal.

The agreed model is a first-class **usage style** declared by the host, not a
client-side `autoauth`/`multiuser` flag:

| Style | Example | Meaning |
|---|---|---|
| `remote` | ERP server/client | Full remote chain, real server sessions |
| `local_open` | music player | Declared local identity, no login UI |
| `local_auth` | diary | Local app, validated session required, no fallback |
| `local_switch` | POS terminal | Local app, teller login/logout/switch, audit follows session |

Run mode remains the chain posture (`remote` vs `local`); identity style chooses
how local identity is applied and what the webview should expect.

## Tasks

- [*] Add `IdentityStyle` enum to `core/abstract` and `core/runtime`, with
  parsing, validation, run-mode compatibility, and convenience predicates.
  - **Files:** `core/abstract/identity_style.go`, `core/runtime/identity_style.go`,
    `core/abstract/runmode.go` (doc updates).
- [*] Thread the style through `runtime.Config`, `HESTIA_IDENTITY_STYLE`,
  `SetupConfig`, `dispatch.SystemOptions`, `SystemModule`, and
  `Application.IdentityStyle()`.
  - **Files:** `core/runtime/config.go`, `core/hestia.go`,
    `core/runtime/dispatch/system.go`, `core/system/module.go`.
- [*] Extend `LocalIdentityDispatcher` with a `RequireSession` posture:
  `local_open` keeps today's fallback; `local_auth`/`local_switch` reject
  ordinary dispatches without validated session claims, while preserving
  system identities and bootstrap-safe auth messages.
  - **Files:** `core/runtime/local-identity-dispatcher.go`,
    `core/runtime/local_identity_test.go`.
- [*] Expose the style in Wails `ConnectionInfo` and add host-side
  `SwitchUser`, plus loopback middleware that overlays the adapter's active
  desktop session so HTTP/media/blob requests follow the logged-in teller.
  - **Files:** `utils/wails/dispatch.go`, `utils/wails/v3.go`,
    `utils/wails/setup.go`, `utils/wails/identity_test.go`.
- [*] Teach the TS Wails client to read the connection metadata and offer
  identity-style/auth helpers (`identityInfo`, `switchUser`).
  - **Files:** `client/packages/core/core/wails-transport.ts`,
    `client/packages/core/wails/index.ts`,
    `client/packages/core/tests/wails-transport.test.ts`,
    `client/packages/core/tests/wails-client.test.ts`.
- [*] Rebuild SDK `dist`; refresh the copied player package only if needed for
  verification.
- [*] Run `go test ./...`, `make test-client`, and the player build.
- [*] Move this document to `todo/done/` and update `todo/index.md`.

## Implementation notes

- Empty style resolves from mode: `remote -> remote`, `local -> local_open`.
  An explicit local style implies local mode when `Mode` is unset; an explicit
  mode still wins and a conflicting pair fails validation.
- Accepted session token types are `""`, `session`, and `elevated`.
  `api_key` and implicit `local` claims do not satisfy a session-required style.
- `HESTIA_IDENTITY_STYLE` accepts aliases such as `local-open`, `open`, `auth`,
  and `switch`; unknown values are rejected at setup.
- Wails `Connection()` always reports identity metadata (`identityStyle`,
  `requiresLogin`, `supportsSwitch`) even if no loopback server is bound. The
  API key is only minted for `local_open`, and only when a loopback base URL
  exists.
- `SwitchUser` is disabled unless the effective style is `local_switch`. A
  failed switch leaves the previous session active.
- The loopback auth bridge attaches the adapter's validated session claims
  before the HTTP auth middleware runs, so media/blob requests made by elements
  that cannot set headers follow the logged-in user.

## Verification

- `go build ./...` and `gofmt` clean.
- `go test ./...` green, including new
  `core/abstract/identity_style_test.go`,
  `core/runtime/local_identity_test.go` session-required cases, and
  `utils/wails/identity_test.go` connection/switch/loopback cases.
- `make test-client`: 325 passed, 4 skipped.
- SDK `dist` rebuilt; `examples/player/frontend` type-checks and builds; the
  player Wails build succeeds.

## Notes

- `X-Session-ID` on blob chunks remains the upload staging session, not an
  account session.
- The loopback API key remains transport infrastructure for `local_open`. In
  session-required styles the loopback middleware carries the adapter's
  validated session identity; media elements cannot set headers.
- Local styles still use the local dispatcher chain: this change controls
  identity selection, not a new authorization model.
