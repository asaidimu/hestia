# CI: configure Wails v3 Linux dependencies

## Context

The root Go module contains the Wails v3 desktop examples
(`examples/player`, `examples/wails-test`). The CI jobs run `go vet ./...` and
`go test ./...`, so they compile the Wails cgo backend even though the examples
are not themselves under test. On Linux, Wails v3 defaults to the GTK4 +
WebKitGTK 6.0 stack (`gtk4`, `webkitgtk-6.0`, `libsoup-3.0`, `x11`), which
`ubuntu-latest` does not provide. CI was failing at package load before reaching
the tests.

A second, independent failure would appear on a fresh checkout:
`examples/player/main.go` embeds `all:frontend/dist`, but that directory only
exists after a frontend build and is gitignored. `examples/wails-test` already
tracks `frontend/dist/gitkeep`; the player had no equivalent placeholder.

## Tasks

- [*] Install the Wails v3 Linux build dependencies in every CI job that loads
  the whole module (`lint`, `test`, `security`).
  - **Files:** `.github/workflows/test.yaml`.
  - **Packages:** `build-essential`, `pkg-config`, `libgtk-4-dev`,
    `libwebkitgtk-6.0-dev`, `libsoup-3.0-dev`, `libx11-dev`.
- [*] Add `examples/player/frontend/dist/gitkeep` (force-added, matching the
  `wails-test` example) so `//go:embed all:frontend/dist` resolves on a clean
  checkout.
- [*] Leave the `test-race` job alone: it scopes to `./core/...`, which has no
  Wails dependency (`go list -deps` confirms zero Wails packages).
- [*] Validate the workflow YAML and prove the player package compiles with only
  the placeholder present (`go build`, `go vet`, `go test ./examples/player`).

## Notes

- The `wails3` CLI is not installed because the current CI jobs only compile and
  test Go packages; they do not run `wails3 build`. A future desktop-build job
  would need the CLI plus Bun/Node for the frontend, but that is out of scope
  for the current test workflow.
- `--no-install-recommends` keeps the install lean; `libx11-dev` is listed
  explicitly because Wails' Linux global-shortcut backend needs `x11.pc`.
- A local Vite build empties `frontend/dist` and therefore deletes `gitkeep`
  from the working tree. This mirrors the existing `wails-test` behavior; the
  tracked file remains in git.

## Verification

- `python3 -c 'yaml.safe_load(...)'` parses both workflow files.
- With `examples/player/frontend/dist` reduced to just `gitkeep`:
  `go build -tags sqlite_fts5 ./examples/player`,
  `go vet -tags sqlite_fts5 ./examples/player`, and
  `go test -tags sqlite_fts5 ./examples/player` all succeed.
- Local `go test -tags sqlite_fts5 ./...` remains green with the GUI
  dependencies present.

## Follow-up

- Confirm the next GitHub Actions run (lint/test/security) is green; CI was not
  executable from this environment.
