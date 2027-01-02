# CLI nomenclature: verb-first grammar (`add`/`remove`/`generate`)

The `hestia` CLI grew three command grammars at once: verb-first (`add
module`, `generate modules`), noun-first (`service new`, `model new`), and
flag-addressed (`model new <name> --module=X --service=Y`). Creation is split
across `init`/`add`/`new`, regeneration lives in two places (`generate
modules` but `service generate`), and the word "feature" names three
unrelated things: the service segment of a message name
(`module:feature:scope:action`), an opt-in *module* kind (`add module
--feature`), and library-internal feature wiring (`generate features`).

## Grammar rules

Every command obeys:

1. Verb-first: `hestia <verb> <resource> [args]`. No noun-first top-level
   groups on the help surface.
2. One verb per semantic: create = `add`, delete = `remove`, regenerate
   derived artifacts = `generate`, wire = `use`/`unuse`, persistence
   pipeline = `migrate`/`sync`.
3. One canonical address: positionals `<module> <service> [<name>]`, never
   `--module`/`--service` flags.
4. Plural = all, singular = one (`generate services` vs `generate service
   <module> <service>`; `migrate` vs `migrate <module>`).
5. A module's opt-in-ness is expressed by attachment (`--cmd`), not by a
   "feature" flag. "Feature" stays only as the documented name of the wire
   segment that actually identifies a service.

## Tasks

- [*] Canonical command tree
  - **Context:** the four resolvers below are the only RunE bodies; the rest
    is registration and deprecation shims over them.
  - **Details:**
    - `add cmd <name>` (unchanged), `add module <name> [--cmd <command>]`
      (core module under `core_dir`; `--cmd` places it under `modules_dir`
      and attaches it to that command — replaces `--feature` + `--cmd`),
    - `add service <module> <service> [--entity E] [--no-model]` (was
      `service new`; `--model` inverts to `--no-model`),
    - `add model <module> <service> <name> [--entity E]`, plus the 2-arg
      form `add model <module> <name>` inferring the sole service (was
      `model new <name> --module=X [--service=Y]`),
    - `remove service <module> <service>` and `remove model <module>
      <service> <name>` (new; `remove` previously only knew modules),
    - `generate service <module> <service>` and `generate services` (was
      `service generate <module> <name>` / `--all`).
  - **Files:** `cmd/hestia/main.go`, `cmd/hestia/core/{scaffold,module,service,model,remove,generate}.go`.
- [*] `add module` stops bundling a service
  - **Context:** old `add module feed [name]` created the module *and* a
    bundled ping service. Bundling obscures the module → service two-step
    model and reserved a second positional. `add module <name>` now creates
    the module shell (module.go, migrations placeholder, collectors with
    zero services — they compile and boot); the ping-stubbed service comes
    from `add service`.
  - **Files:** `cmd/hestia/core/module.go`.
- [*] Deprecated shims (one stderr warning, then forward)
  - **Context:** the exact command strings are load-bearing: the README,
    `skills/SKILL.md` and the AGENTS.md template instruct agents to run
    them mechanically. Old forms keep working through the transition:
    `service new <module> <name>` → `add service`; `service generate …`
    (incl. `--all`) → `generate service(s)`; `model new <name>
    --module/--service/--entity` → `add model`. The `service`/`model` groups
    are `Hidden` so they vanish from `--help` without breaking muscle
    memory. `add`'s `scaffold` alias is dropped (anansi's `scaffold` is
    deliberately not mounted; the alias collides with it).
  - **Details:** drop the shims in a later release once docs/agents have
    moved (tracked here so the removal is a deliberate act).
  - **Files:** `cmd/hestia/core/{service,model,scaffold}.go`.
- [*] `generate features` hidden
  - **Context:** library-repo-internal wiring; noise in every user's
    `--help`.
  - **Files:** `cmd/hestia/core/generate.go`.
- [*] Tests move to the canonical forms; shims get forwarding tests
  - **Files:** `cmd/hestia/core/{module,model_migrate,sync}_test.go`.
- [*] Docs and generated AGENTS.md stay in sync with the new grammar
  - **Files:** `README.md` (command block + model workflow), `skills/SKILL.md`,
    `skills/references/feature-template.md`, `docs/guide/services.md`,
    `docs/guide/streaming.md`, `agentsMD` in
    `cmd/hestia/core/agents.go`.

## Follow-ups

- [ ] Drop the deprecated shims (`service new|generate`, `model new`) once
  downstream docs and agent skills have moved to the canonical spellings.
