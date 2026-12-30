# Module-scoped models and migrations

## Context

Feature modules under `modules_dir` are selectable per command through
`hestia.json` `commands.<cmd>.uses`. Before this work, schemas and migrations
were generated project-wide: one root `migrations/` package and
`schemas.lock.json`, applied through a manually wired `SetupConfig.Migrate`.
That meant an unused feature module could still create collections in every
command binary, and `use`/`unuse` had no effect on migrations.

Design agreed with the user:

- **Service owns models.** Schemas and generated models stay per service,
  matching `core/system/users/model/`. Generated model files are
  `<entity>.model.go` (strip `.schema.json`), not `.schema.model.go`.
- **Module owns migrations.** Each module has `<module>/migrations/` with its
  own `schemas.lock.json`, migration files and generated `registry.go`.
- **Module owns application.** `abstract.Module` gains
  `Migrate(ctx, base.Persistence) error`; boot runs every selected module's
  `Migrate` before any module's `Setup`. Unused feature modules are not imported
  by `autogen.<Command>Modules()`, so their migration packages and collections
  stay out of that command.
- **CLI entry points.** `hestia model new <name> --module=<m> [--service=<s>]`
  creates a service model; `hestia migrate [module]` normalizes and generates
  migrations per module (all modules when omitted); the mounted anansi `schema`
  and `migrate` commands are replaced. `hestia sync` runs all modules.
- **Enforcement.** Schemas must live under `<module>/<service>/model/`; module
  names must be unique across `core_dir` and `modules_dir`; collection names
  must be unique across modules; new-style projects cannot override schema
  paths through root `anansi.json`. Legacy configs (`modules` list / hestia's
  own repo / explicit `anansi.json` paths) keep the old global path.

## Tasks

- [*] Runtime lifecycle
  - **Files:** `core/abstract/module.go`, `core/runtime/module/module.go`,
    `core/internal/boot/app.go`, `core/system/module.go`, boot lifecycle tests.
  - Add `Migrate(ctx context.Context, p base.Persistence) error` to
    `abstract.Module`; no-op on `BaseModule`.
  - Run module migrations in topological order before `Setup` in
    `RegisterModules`.
  - Move `core/internal/migrations.Apply` behind `SystemModule.Migrate`; remove
    direct calls from `Boot` and `Reset` so all modules use one lifecycle path.
  - Add tests that migration runs before setup and that failures name the module.

- [*] Module layout and scaffolding
  - **Files:** `cmd/hestia/core/module.go`, `cmd/hestia/core/project.go`,
    `cmd/hestia/core/service.go`, tests.
  - `add module` creates `migrations/registry.go` placeholder (no-op `Apply`)
    and generates `module.go` with `Migrate` importing the module's migrations
    package; initial service gets `model/` directory.
  - `service new --model` and new `model new` share one schema/model creation
    path. Add `hestia model new` (`--module`, `--service`, `--entity`) with
    single-service inference and errors for missing/ambiguous service.
  - Per-module anansi config: glob `<module>/**/model/**/*.schema.json`, lockfile
    `<module>/migrations/schemas.lock.json`, migrations dir
    `<module>/migrations`, generator options inherited from root config.
  - Update hestia's naming/codegen docs for `<entity>.model.go`. Note: go-anansi
    *currently* writes `<entity>.schema.model.go`; until upstream changes output
    naming, hestia cannot force a different extension without renaming generated
    files (track separately if upstream is not changed in this task).

- [*] Migration/model commands
  - **Files:** new `cmd/hestia/core/migrate.go`, `cmd/hestia/core/model.go`,
    `cmd/hestia/core/anansi.go`, `cmd/hestia/core/sync.go`, `cmd/hestia/main.go`.
  - Remove anansi `schema` and `migrate` from mounted commands; add hestia
    `model new` and `migrate [module] [--check] [--dry-run]` (plus module-scoped
    squash). Legacy configs still run the global anansi config path.
  - `sync` runs migrate for every module, then model codegen over
    `<dirs>/*/*/model/**/*.schema.json`, service wiring, module registry.
  - Validate stray schemas outside service `model/` directories and duplicate
    collection names across modules.

- [*] Tests and docs
  - **Files:** `cmd/hestia/core/*_test.go`, `README.md`, `skills/SKILL.md`,
    `skills/references/*`, `todo/pending/framework-dir.md`.
  - Update tests for per-module layout and new CLI surface; add regression test
    reproducing the scratch example: a feature module absent from `uses` has no
    import/migration in the command binary.
  - Run `go test ./cmd/hestia/...`, runtime/boot tests, and an end-to-end temp
    project build with `GOPROXY=off` if needed.

## Outcome

- `abstract.Module` now includes `Migrate(ctx, base.Persistence) error` with a
  no-op on `module.BaseModule`; `boot.Application.RegisterModules` runs every
  selected module's `Migrate` in dependency order before any module's `Setup`.
  `SystemModule.Migrate` owns `core/internal/migrations.Apply`; direct calls
  were removed from `Boot` and `Reset`.
- Module scaffolding creates `<module>/migrations/registry.go` (placeholder
  `Apply`, overwritten by generated registry after the first migrate) and
  generates `module.go` implementing `Migrate` via the module's migrations
  package. Service models live under `<module>/<service>/model/`, generated as
  `<entity>.model.go` (hestia renames anansi's `.schema.model.go` output in
  module-scoped projects).
- Added `hestia model new <name> --module=<module> [--service=<service>]
  [--entity=<entity>]` with single-service inference and ambiguity/missing
  service errors, sharing `Project.createServiceModel` with `service new --model`.
- Added `hestia migrate [module] [--check|--dry-run]` and `hestia migrate squash
  <collection> --module=<module>`; mounted anansi `schema` and `migrate` are
  removed. Per-module anansi configs pin schema glob, lockfile and migrations
  directory to each module and inherit root generator options.
- `hestia sync` migrates every module, generates models, wires services and
  regenerates the single module registry; `--check` checks all modules and
  `--dry-run` writes nothing. Legacy configs keep the project-wide anansi path.
- Added module-project validation: duplicate module names/packages across
  `core_dir` and `modules_dir`, schemas outside `<module>/<service>/model/`,
  duplicate collection names across modules (schemas + lockfiles), and root
  `anansi.json` schema path overrides in module-scoped projects are rejected.
- Tests added/updated in `cmd/hestia/core` and boot lifecycle; verified with
  `go test ./cmd/hestia/... ./core/abstract ./core/runtime/module
  ./core/internal/boot ./core/system`, `go build ./...`, and end-to-end temp
  project builds including an unused feature module absent from the command
  binary's dependency graph. Docs updated in `README.md`, `skills/SKILL.md`,
  `skills/references/*`, and `todo/pending/framework-dir.md`.
