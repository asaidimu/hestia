# Music-player YouTube importer as a Hestia module

## Context

`examples/music-player` (a copy of `examples/player`) shipped its YouTube
importer as a manual Wails service: `app.RegisterService(application.NewService(ytSvc))`,
a dead `youtube/module.go`, and a frontend that called
`window.go.main.YouTubeService`. That is the anti-pattern the module system
exists to replace.

This workstream migrates the importer to the real module pattern and fixes the
core DI bug that blocked it.

## Core bug: later `RegisterModules` batches could not register providers

- [*] **Root cause:** `Application.Boot` registers the system module via
  `RegisterModules`, which ends with `rt.Rebuild()` and seals the DI container.
  `hestia.Setup` then registers `SetupConfig.Modules` in a second
  `RegisterModules` batch, so each user module's `Setup` received a sealed
  container. `abstract.RegisterInstance`/`Register` failed with
  `container is already built`.
- [*] Added `Reopen()` to `abstract.Container` and `di.Container`
  (`core/abstract/container.go`, `core/runtime/di/container.go`): it unseals the
  container without dropping registered providers or cached singletons.
- [*] `RegisterModules` now calls `rt.Reopen()` before the batch's `Setup`
  phase and still seals with `Rebuild()` afterwards
  (`core/internal/boot/app.go`). Invariant: every module `Setup` gets a
  writable container, regardless of how many batches preceded it.
- [*] Regression tests:
  `TestReopenAllowsRegisteringAfterBuild` (`core/runtime/di/container_test.go`)
  and `TestRegisterModulesLaterBatchCanRegisterProviders`
  (`core/internal/boot/lifecycle_test.go`).

## Example migration

- [*] `youtube.Service` takes `base.Persistence`, `*blobutil.Service`, data dir,
  and `*zap.Logger`; no longer depends on `*hestia.Application`.
- [*] DTOs/registrations: `youtube:import:job:create`, `...:get`, `...:list`,
  `...:cancel` with input schemas, `ResourceIDField: "job_id"`, document
  outputs, and real context cancellation.
- [*] `youtube.Module` registers `*Service` in `Setup`, seeds `authenticated`
  policies, exposes `Capabilities`, and warms yt-dlp in `Start` (background) so
  first-run downloads never block the window.
- [*] Blob writes go through `blobutil.Service` namespaces (`audio`,
  `artwork`) instead of raw files under the data dir.
- [*] `main.go` wires `youtube.NewModule()` into `SetupConfig.Modules`; removed
  `EnsureReady()` before `Run` and `app.RegisterService`.
- [*] Frontend dispatches messages through the client transport
  (`getClient().client.dispatch`) because `HestiaClient` itself has no
  `dispatch` method and module messages are not in the generated route table;
  the dialog polls job status and cancels on dismiss
  (`frontend/src/services/youtube.ts`,
  `frontend/src/studio/ImportYouTubeDialog.tsx`).
- [*] UI consistency: import action is a secondary `btn btn-outline` with a
  `Download` icon next to the primary upload action; dialog actions live in the
  `Modal` footer with `btn btn-ghost`/`btn btn-primary`. Both studio actions are
  portaled as direct children of `.studio-actions`; wrapping them in a
  `.row` (a grid class used for track rows) previously collapsed the header
  buttons.
- [*] Progress survives dismissal: jobs live in
  `frontend/src/state/youtube-imports.tsx`, a provider mounted above the router
  (`App.tsx`). The dialog only renders that state, polling and completion
  notifications continue while it is closed, and the Studio header swaps the
  Import button for a live status button with percentage and inline bar.
- [*] Progress unit bug fixed: the module reports progress `0–100` but
  `ProgressBar` expects `0–1`; `progressFraction()` converts at the render
  boundary, so bars actually move.
- [*] First import no longer blocks: `StartImport` returns a queued job
  immediately and `run()` performs `EnsureReady()` under a new `preparing`
  stage (`youtube/service.go`), so a cold yt-dlp download reports progress
  instead of freezing the dialog on "Starting…".
- [*] Import UI redone to match the studio: `ImportCard` with status icon and
  progress, URL field/hints, error banner, and a compact recent-import history;
  styles added under `youtube imports` in `frontend/src/styles.css`.

## Verification

- [*] `go test -count=1 ./core/runtime/di/ ./core/internal/boot/`
- [*] `go build ./...` (repo root)
- [*] `go test -count=1 ./...` and `make build` in `examples/music-player`
- [*] `TestYouTubeModuleRegisters` boots a real app and asserts all four
  importer messages are registered.

## Files

- `core/abstract/container.go`, `core/runtime/di/container.go`,
  `core/internal/boot/app.go` (+ tests)
- `examples/music-player/main.go`
- `examples/music-player/boot_test.go`
- `examples/music-player/youtube/{module,service,dto,registrations,schema_test}.go`
- `examples/music-player/frontend/src/services/youtube.ts`
- `examples/music-player/frontend/src/state/youtube-imports.tsx`
- `examples/music-player/frontend/src/studio/ImportYouTubeDialog.tsx`
- `examples/music-player/frontend/src/studio/MusicStudio.tsx`
- `examples/music-player/frontend/src/studio/StudioPage.tsx`
- `examples/music-player/frontend/src/App.tsx`
- `examples/music-player/frontend/src/styles.css`
