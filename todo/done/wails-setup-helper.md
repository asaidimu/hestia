# Unified Wails setup helper

## Context

Wiring Hestia into a Wails v3 desktop app currently takes ~70 lines in
`examples/wails-test/main.go`:

1. `hestia.Setup` with `Mode: local`, a persistence factory, bootstrap seed and
   admin credentials.
2. Read the system module and build a `wails.Adapter` by manually passing the
   dispatcher chain, internal dispatcher, credentials provider, registrations
   and run mode.
3. Construct `application.New` with embedded assets, the `/api` middleware and
   the Wails service/middleware.
4. `wails.Attach`, create a window, run Wails, and separately remember to close
   Hestia.

The example also never calls `hestia.Application.Start`, so module `Start`
hooks are skipped, and no shutdown hook stops modules when the window closes.
Every downstream app repeats this wiring and can easily get it subtly wrong.

`hestia.Setup` cannot absorb the Wails parts because core must not depend on
Wails. The wrapper belongs in `utils/wails`, which already depends on both.

## Proposal

Add `wails.Setup`, a desktop entry point that returns a small `wails.App`
wrapper owning the Hestia application, adapter and Wails application:

```go
app, err := wails.Setup(wails.SetupConfig{
    Hestia: hestia.SetupConfig{
        ProjectName:       "my-desktop-app",
        ForceBootstrapped: true,
        AdminEmail:        "admin@localhost",
        AdminPassword:     "password123",
    },
    Name:   "My Desktop App",
    Assets: assets,
    Window: &application.WebviewWindowOptions{Title: "My Desktop App"},
})
if err != nil {
    log.Fatal(err)
}
if err := app.Run(); err != nil {
    log.Fatal(err)
}
```

`Setup` should:

- Default `Hestia.Mode` to `runtime.RunModeLocal` and default the persistence
  factory to SQLite when the caller did not supply one (desktop apps need a
  backend; SQLite is the embedded default).
- Replace the default HTTP/CLI interfaces with none (`BuildInterfaces` returns
  an empty slice) unless the caller supplied one, because Wails serves the API
  from its asset server. This also makes `app.Start()` safe: it starts module
  lifecycle hooks without binding a port.
- Build the adapter from the application in one call (`NewForApp`) instead of
  repeating the dispatcher/credentials/registrations wiring.
- Build `application.Options` from the caller's options, default name/assets,
  chain `V3RouteMiddleware(adapter)` onto the asset middleware, and call
  `Attach`.
- Optionally create the initial window from `SetupConfig.Window`.
- Call `Hestia.Start()` in `Run()` (policies + module lifecycle) and stop/close
  Hestia from a Wails `OnShutdown` hook. `App.Close()` remains safe for early
  exits and is idempotent.

Expose the underlying parts on `wails.App` for advanced use:

- `Hestia *hestia.Application`
- `Adapter *Adapter`
- `Desktop *application.App` (or embed it)

## Status

Implemented.

- `hestia.Application.RunMode()` exposes the effective mode after env and
  `SetupConfig` overrides.
- `wails.NewForApp(app, Options)` derives the dispatcher chain, internal
  dispatcher, credentials provider, registrations and mode from a booted app.
- `wails.Setup(wails.SetupConfig)` boots Hestia, builds the adapter/Wails app,
  defaults local mode + embedded SQLite, removes the default HTTP/CLI
  interfaces (while preserving `Hestia.Interfaces`), installs the asset handler
  and `/api` middleware, calls `Attach`, and optionally creates one window.
- `wails.App` embeds `*application.App` and owns `Hestia`/`Adapter`. `Run`
  starts module lifecycle hooks and the Wails loop; Hestia shuts down through
  Wails' `OnShutdown` hook. `Close` is idempotent for early exits.
- `examples/wails-test/main.go` shrank from ~75 lines of wiring to a config
  literal and `app.Run()`.

Verification:

- `go build ./...` passes.
- `go test ./core/... ./utils/wails/...` passes.
- `wails3 build` in the demo succeeds and still generates 1 service / 7
  methods.
- `README.md` now documents `wails.Setup` and the advanced
  `NewForApp` + `Attach` path.

## Tasks

- [*] Add `Application.RunMode()` so the adapter uses the effective mode after
      env overrides.
- [*] Add `wails.NewForApp(app, Options)` to derive dispatcher/credentials/
      registrations/mode from a booted Hestia app.
- [*] Add `utils/wails/setup.go` with `SetupConfig`, `App`, `Setup`, `Run`,
      `Close`.
- [*] Default local mode, SQLite persistence, no HTTP/CLI interfaces, asset
      handler and API middleware.
- [*] Start Hestia modules in `Run`; stop/close on `OnShutdown`.
- [*] Add tests for middleware composition, nil adapter input and the
      un-booted cleanup path.
- [*] Rewrite `examples/wails-test/main.go` to use `wails.Setup`.
- [*] Update the Wails docs/README usage and the todo index.
- [*] Verify `go build ./...`, `go test ./utils/wails/... ./core/...`, demo
      frontend build and `wails3 build`.

## Files

- `utils/wails/setup.go` (new)
- `utils/wails/dispatch.go`
- `utils/wails/v3.go`
- `core/hestia.go`
- `core/internal/boot/app.go`
- `examples/wails-test/main.go`
- `todo/index.md`

## Risks

- `utils/wails` importing `core/persistence/sqlite` links cgo SQLite into every
  app that imports the Wails helper. Wails already requires cgo; callers with a
  different backend override `Hestia.PersistenceFactory`.
- The helper must not swallow a caller-supplied `BuildInterfaces`, asset
  middleware, window options or shutdown hook.
- `hestia.Application.Start` must run exactly once; `Run` and `Close` need to
  stay idempotent because Wails may end the process without returning from
  `Run`.
