# Explicit run modes for the dispatcher chain (`remote` / `local`)

Status: **done**. Desktop apps now opt out of server-only dispatcher links by
declaring `runtime.RunModeLocal` at startup; the guard validates against the
selected mode's canonical chain, so security is weakened only explicitly.

## Outcome

- [*] Added `abstract.RunMode` (`remote` = default/zero value, `local` = explicit
  opt-in) in `core/abstract/runmode.go`, with `Validate`/`ParseRunMode`.
  `core/runtime.RunMode` is an alias so `runtime` and `runtime/dispatch` share
  it without an import cycle.
- [*] Added `Config.RunMode`, `SetupConfig.Mode`/`LocalUserID`, and the
  `HESTIA_RUN_MODE` env override. `Setup` validates the mode and logs the
  effective posture (`mode=remote|local`).
- [*] Mode-specific canonical chains in `core/runtime/chain.go`:
  - remote: `sanitization → bootstrap → secure → ratelimit → throttle → tenant → blob → audit`
  - local: `sanitization → bootstrap → localIdentity → tenant → blob → audit`
  `ValidateForMode`/`NewGuardedChainEditorForMode` enforce the selected order;
  the remote path keeps `Validate`/`NewGuardedChainEditor` as defaults.
- [*] Added `LocalIdentityDispatcher` (`core/runtime/local-identity-dispatcher.go`)
  which injects the declared local user's claims before `tenant`/`blob`/`audit`
  without token validation, policy evaluation, or rate limiting. Existing session
  and system identities are preserved.
- [*] `SystemModule.canonicalChainEntries` builds the chain for
  `opts.RunMode`; local uses `opts.LocalUserID` or the seeded admin.
- [*] Removed the provisional `wails.Options.LocalUserID` auth bypass from
  `utils/wails/dispatch.go` — identity now comes from the dispatcher chain.
- [*] Safety rails: local mode defaults the HTTP interface to `127.0.0.1` and
  rejects any interface whose `BindAddr()` is non-loopback; local mode without a
  local user identity fails setup.
- [*] `examples/wails-test` boots with `Mode: runtime.RunModeLocal`,
  `ForceBootstrapped`, and known admin credentials; verified that
  `system:core:heartbeat` and `system:collections:user:query` return 200 with no
  session, no `AUTH_REQUIRED`, and no bootstrap errors.
- [*] Dropped `cmd/hestia-desktop` entirely (staged for removal): it existed
  only as a placeholder around the fake embedded frontend, and
  `examples/wails-test` is a complete, functional demonstration of
  already-bootstrapped local startup.
- [*] Tests: canonical orders/guard rules for both modes, local identity
  injection/preservation, `RunMode` parsing, and local interface loopback
  validation. `go test ./...`, client core tests (309 passed), demo frontend
  build, and `wails3 build` all pass.
- [*] Fixed `client/packages/core` build: `dts.cjsReexport: true` emits the
  `dist/index.d.cts` required by the exports map and avoids a tsdown/rolldown
  race that failed `bun run build` with `Cannot use export statement outside a
  module`.

## Design notes

- **Why a mode, not a bypass:** `GuardedChainEditor` exists so embedders cannot
  silently remove security-critical links. A mode selects the threat model up
  front; the guard then protects that model's chain. In local mode `secure`,
  `ratelimit`, and `throttle` are simply not registered.
- **Why keep tenant/sanitization/bootstrap/blob/audit locally:** tenant is cheap
  context scoping that supports per-user tenants; the rest are data-correctness
  links, not network trust links.
- **Why keep localIdentity:** handlers, audit, and tenant still need an identity.
  It declares one instead of validating one.

## Files

- `core/abstract/runmode.go` (+ test), `core/runtime/runmode.go`
- `core/runtime/chain.go`, `chain_validate_test.go`
- `core/runtime/local-identity-dispatcher.go` (+ test)
- `core/runtime/config.go`, `core/runtime/dispatch/system.go`
- `core/hestia.go` (+ `core/hestia_runmode_test.go`)
- `core/system/module.go`, `core/internal/boot/app.go`
- `core/interface/http/config.go` (`Host`), `core/interface/http/server.go` (`BindAddr`)
- `utils/wails/dispatch.go`
- `examples/wails-test/main.go`
- `client/packages/core/tsdown.config.ts`
- `README.md`, `todo/index.md`
