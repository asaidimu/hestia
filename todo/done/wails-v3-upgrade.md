# Upgrade Wails v2 → v3

## Context

The repo depended on `github.com/wailsapp/wails/v2 v2.12.0` and shipped an
integration adapter (`utils/wails/dispatch.go`) plus a demo app
(`examples/wails-test/`). Wails v3 is a ground-up rewrite: the app/window
lifecycle, service bindings, runtime API, CLI (`wails3`), config schema and
generated frontend bindings all changed. The migration removes v2 entirely:
no v2 Go module, no v2 config, no `window.go`/`window.runtime` fallback in the
TypeScript client.

## Outcome

- [*] Bumped `go.mod` / `go.sum` from `github.com/wailsapp/wails/v2` to `github.com/wailsapp/wails/v3@v3.1.0`; no v2 dependency remains.
- [*] Added `utils/wails/v3.go`: `V3Service` (bounded binding surface: `Dispatch`, `Login`, `Logout`, `IsAuthenticated`) and `V3RouteMiddleware`, which routes `/api` to `adapter.Handler()` while leaving other paths to embedded assets.
- [*] Ported `examples/wails-test/main.go` to `application.New`, `app.Window.NewWithOptions`, `AssetFileServerFS`, and the API middleware. (`cmd/hestia-desktop` was later dropped in favor of the example — see [`desktop-run-mode.md`](desktop-run-mode.md).)
- [*] Replaced `examples/wails-test/wails.json` with v3 `build/config.yml` + `Taskfile.yml`; `Makefile` now invokes `wails3`.
- [*] Rewrote TS `WailsTransport` for v3 only: injected/generated binding via `WailsTransportConfig.bindings` plus optional `baseUrl` HTTP transport for blob/stream paths; no legacy `window.go` path. Updated tests.
- [*] Generated `examples/wails-test/frontend/bindings/` with `wails3 generate bindings -ts -names`, added `@wailsio/runtime@^3.1.0`, and wired `frontend/src/main.ts` to the generated binding + `Events`.
- [*] Removed `examples/wails-test/frontend/wailsjs/**`.
- [*] Verified: `go build ./...`, client typecheck/build + 7 WailsTransport tests, demo frontend typecheck/build, and `wails3 build` on `examples/wails-test`.

## Notes

- Wails v3 service routes strip the route prefix before calling an `http.Handler` service. Rather than relying on that, `/api` is routed through asset-server middleware so `Adapter.Handler()` still sees full `/api/...` paths.
- Generated bindings call `Call.ByName("github.com/asaidimu/hestia/utils/wails.V3Service.Dispatch", ...)`. Keep the exported service methods stable or regenerate bindings.
- `Adapter.Dispatch` still returns a `Response` with embedded `status`, matching the client transport contract.
- Both desktop entrypoints now call `hestia.Setup(...)` before constructing the adapter. Without it, anansi's document factory is unconfigured and `V3Service.Dispatch` panics with `ERR_DATA_FACTORY_NOT_CONFIGURED`. Verified with a temporary boot + `system:core:heartbeat` dispatch check.
- Follow-up: explicit `remote`/`local` run modes now select the canonical dispatcher chain (see [`desktop-run-mode.md`](desktop-run-mode.md)). Local mode removes the server-only links and injects a declared local identity; both desktop entrypoints opt in.

## Files

- `go.mod`, `go.sum`
- `utils/wails/v3.go`
- `cmd/hestia-desktop/` (removed later — the Wails example covers desktop startup)
- `examples/wails-test/main.go`, `Taskfile.yml`, `build/config.yml`, `Makefile` (removed `wails.json`)
- `examples/wails-test/frontend/src/main.ts`, `frontend/package.json`, `frontend/tsconfig.json`, `frontend/bindings/**`
- `client/packages/core/core/wails-transport.ts`, `client/packages/core/tests/wails-transport.test.ts`
- `README.md`, `todo/index.md`
