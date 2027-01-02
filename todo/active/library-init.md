# `hestia init --library`: reusable-module repositories (pkg/ layout)

`hestia init` is app-shaped: it always writes a `commands` entry, a
`cmd/<name>/main.go` application entry point and an app Makefile. A
reusable-module library (modules imported by other projects via
`SetupConfig.Modules`) is today an init-then-strip exercise.

The library layout puts each module under `<repo>/pkg/<module>/` and treats
every module as a published unit: it ships with a README (consumer wire-up,
layout, ownership table) and a package doc.

## Design

- `hestia.json`: `{"module": <path>, "core_dir": "pkg", "autogen":
  "internal/autogen"}` — no `commands`. Setting `core_dir` alone gives the
  module-scoped machinery (per-module migrations under
  `<module>/migrations/`, the `pkg/*/*/model/**` schema glob) while the
  no-commands registry falls back to the legacy project-wide `Modules()`
  (the same shape as hestia's own repository). `modules_dir` stays at its
  default and the directory is simply absent.
- Consumers never regenerate the library's code: they import
  `<module-path>/pkg/<module>` and pass `mod.New()` to
  `hestia.SetupConfig.Modules`. The autogen registry only scans local
  directories.
- No `cmd/`, no `.env.example`, no `.gitignore` write, no app Makefile.
  Makefile targets: `test`, `sync`, `check`.
- AGENTS.md gets a library variant (module library orientation: layout table
  with pkg/, consumption snippet, no .env/entry-point references).
- `add module` in a no-commands (library) project additionally writes
  `pkg/<module>/README.md` and `pkg/<module>/doc.go`. `--cmd` without
  commands fails with a library-specific message instead of "unknown
  command".

## Tasks

- [*] `init --library` flag and scaffolding branch
  - **Files:** `cmd/hestia/core/init.go`.
- [*] Library AGENTS.md template (installAgentFiles gains a library flag)
  - **Files:** `cmd/hestia/core/agents.go`.
- [*] Per-module docs on `add module` in library projects + clearer `--cmd`
  error (`Project.isLibrary()`)
  - **Files:** `cmd/hestia/core/module.go`, `cmd/hestia/core/project.go`.
- [*] Tests: library init scaffold, full init→module→service→build flow,
  app-vs-library doc emission, `--cmd` error
  - **Files:** `cmd/hestia/core/init_test.go` (new),
    `cmd/hestia/core/module_test.go`.
- [*] Docs: README CLI section, skills/SKILL.md Stage 1
  - **Files:** `README.md`, `skills/SKILL.md`.

## Follow-ups

- [ ] Service-level test scaffolding (`handler_test.go` stub on `add
  service`) — needs a lightweight dispatch test pattern; tracked separately.
- [ ] `hestia generate sdk` for a library emits a consumer-facing manifest
  (useful for documenting wire contracts of published modules).
