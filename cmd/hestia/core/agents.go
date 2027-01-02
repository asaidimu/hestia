package core

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/spf13/cobra"

	ananskill "github.com/asaidimu/go-anansi/v8/skills/anansi"
	hestiaskills "github.com/asaidimu/hestia/skills"
)

// agentsMD is the AGENTS.md written into hestia projects: a lean orientation
// layer that points at the two installed skills and pins the non-negotiable
// workflow rules. %s receives the Go module path.
const agentsMD = `# AGENTS.md

## What this project is

A hestia application (module %s): an embedded Go application kernel — auth,
authorization, schema-driven persistence, blobs, notifications, scheduling,
audit — exposed over HTTP. Everything is derived from named messages
(` + "`module:feature:scope:action`" + `); routes, policies and SDK methods are
generated, never hand-registered.

## Skills (read before working)

Two project-scoped agent skills are installed under ` + "`.agents/skills/`" + `:

- **hestia** — the staged workflow (init → module → model → service →
  autogen → test → fix), the message wire contract, and the codegen gates.
  Start here for every task; it routes work to a stage.
- **anansi** — the persistence layer (schema.json, migrations, codegen,
  ModelCollection, QDSL). Reach for it in the Model stage.

Refresh both after upgrading hestia: ` + "`hestia agents`" + `.

## Layout

| Path | Meaning |
|---|---|
| ` + "`hestia.json`" + ` | project config — module, core_dir, modules_dir, autogen. CLI codegen requires it. |
| ` + "`core/`" + ` | always-loaded modules |
| ` + "`modules/`" + ` | opt-in feature modules |
| ` + "`internal/autogen/modules.go`" + ` | generated module registry — never hand-edit |
| ` + "`cmd/<app>/main.go`" + ` | entry point |
| ` + "`.env`" + ` | local settings (SESSION_SECRET is required) |

## The loop

1. Model: ` + "`model/<service>/<entity>.schema.json`" + ` (+ projections).
2. ` + "`hestia sync`" + ` (migrations → codegen → service wiring → registry).
3. Service: typed handlers with ` + "`@hestia.register`" + ` — typed views,
   exactly-4-segment message names.
4. Regenerate: ` + "`hestia generate services && hestia generate modules`" + `.
5. SDK (when a TS client is in play): ` + "`hestia generate sdk`" + ` — zero
   warnings, no ` + "`unknown`" + ` returns.
6. Test: unit via dispatch, plus one live HTTP check per operation.

## Hard rules

- Never hand-edit generated files: ` + "`*.model.go`" + `, ` + "`registrations.go`" + `,
  ` + "`policies.go`" + `, module ` + "`migrations/registry.go`" + `, ` + "`internal/autogen/modules.go`" + `.
- Handlers return typed views (` + "`(*model.XView, error)`" + `) or declare
  ` + "`output=\"Type\"`" + ` on raw results; a document result with no ` + "`Output:`" + `
  produces ` + "`unknown`" + ` in the SDK.
- Input sections carry no ` + "`required=true`" + ` (upstream validation bug) —
  enforce requiredness in handlers.
- Handler/service/model errors use go-anansi ` + "`common.SystemError`" + `
  (stable codes), not ` + "`fmt.Errorf`" + `.
`

// agentsMDLibrary is the AGENTS.md written into hestia module libraries: a
// repository of reusable modules consumed by applications via
// hestia.SetupConfig.Modules. %s receives the Go module path.
const agentsMDLibrary = `# AGENTS.md

## What this project is

A hestia module library (module ` + "`%s`" + `): reusable modules —
schema-driven persistence, message handlers, policies — that applications
embed via hestia.SetupConfig.Modules. It is not an application: no entry
point, no server, no .env. Consuming projects decide what to load.
Everything is derived from named messages (` + "`module:service:scope:action`" + `).

## Skills (read before working)

Two project-scoped agent skills are installed under ` + "`.agents/skills/`" + `:

- **hestia** — the staged workflow (init → module → model → service →
  autogen → test → fix), the message wire contract, and the codegen gates.
  Start here for every task; it routes work to a stage.
- **anansi** — the persistence layer (schema.json, migrations, codegen,
  ModelCollection, QDSL). Reach for it in the Model stage.

Refresh both after upgrading hestia: ` + "`hestia agents`" + `.

## Layout

| Path | Meaning |
|---|---|
| ` + "`hestia.json`" + ` | project config — module, core_dir (pkg), autogen |
| ` + "`pkg/<module>/`" + ` | one directory per reusable module |
| ` + "`pkg/<module>/module.go`" + ` | module lifecycle — Name/Migrate/Setup/Capabilities (hand-written) |
| ` + "`pkg/<module>/README.md`" + ` | the module's docs and consumer wire-up snippet |
| ` + "`pkg/<module>/migrations/`" + ` | generated migration registry + lockfile |
| ` + "`internal/autogen/modules.go`" + ` | generated module registry — never hand-edit |

## The loop

1. Module: ` + "`hestia add module <name>`" + ` → pkg/<name> + README + doc.go.
2. Model: ` + "`hestia add model <module> <service> <name>`" + ` (schema first).
3. ` + "`hestia sync`" + ` (migrations → codegen → service wiring → registry).
4. Service: typed handlers with ` + "`@hestia.register`" + ` — exactly-4-segment
   message names.
5. Test: ` + "`go test ./...`" + `.

## Hard rules

- Never hand-edit generated files: ` + "`*.model.go`" + `, ` + "`registrations.go`" + `,
  ` + "`policies.go`" + `, module ` + "`migrations/`" + `, ` + "`internal/autogen/modules.go`" + `.
- Handlers return typed views (` + "`(*model.XView, error)`" + `) or declare
  ` + "`output=\"Type\"`" + ` on raw results.
- Handler/service/model errors use go-anansi ` + "`common.SystemError`" + `
  (stable codes), not ` + "`fmt.Errorf`" + `.

## Consumption

Applications import this library's modules and wire them by hand; the
registry only scans local directories:

    import billing "MODULE/pkg/billing"

    app, err := hestia.Setup(hestia.SetupConfig{
        // ...
        Modules: []hestia.Module{billing.New()},
    })

Module migrations apply at the consumer's boot via ` + "`Module.Migrate`" + `.
`

// installSkillFS copies every file of an embedded skill into target,
// overwriting existing files so installs double as refreshes (the same
// semantics as anansi's installer).
func installSkillFS(fsys fs.FS, target string, dryRun bool) error {
	var files []string
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk skill assets: %w", err)
	}
	sort.Strings(files)

	for _, f := range files {
		dest := filepath.Join(target, filepath.FromSlash(f))
		if dryRun {
			fmt.Printf("would install: %s\n", dest)
			continue
		}
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return fmt.Errorf("read embedded %s: %w", f, err)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return fmt.Errorf("create dir %s: %w", filepath.Dir(dest), err)
		}
		if err := os.WriteFile(dest, data, 0644); err != nil {
			return fmt.Errorf("write %s: %w", dest, err)
		}
	}
	if !dryRun {
		fmt.Printf("installed skill (%d files): %s\n", len(files), target)
	}
	return nil
}

// installAgentsMD writes AGENTS.md into root unless one already exists (it
// is user-editable project documentation — never clobber it). Library
// projects get the module-library orientation template.
func installAgentsMD(root, modPath string, dryRun, library bool) error {
	dest := filepath.Join(root, "AGENTS.md")
	if _, err := os.Stat(dest); err == nil {
		fmt.Printf("Skipped %s (already exists)\n", dest)
		return nil
	}
	if dryRun {
		fmt.Printf("would install: %s\n", dest)
		return nil
	}
	template := agentsMD
	if library {
		template = agentsMDLibrary
	}
	if err := os.WriteFile(dest, []byte(fmt.Sprintf(template, modPath)), 0644); err != nil {
		return fmt.Errorf("write %s: %w", dest, err)
	}
	fmt.Printf("Wrote %s\n", dest)
	return nil
}

// installAgentFiles installs both agent skills (hestia's and anansi's) and the
// AGENTS.md orientation file into a hestia project root. Library projects
// get the module-library AGENTS.md.
func installAgentFiles(root, modPath string, dryRun, library bool) error {
	if err := installSkillFS(hestiaskills.FS, filepath.Join(root, ".agents", "skills", "hestia"), dryRun); err != nil {
		return err
	}
	if err := installSkillFS(ananskill.FS, filepath.Join(root, ".agents", "skills", "anansi"), dryRun); err != nil {
		return err
	}
	return installAgentsMD(root, modPath, dryRun, library)
}

// wrapAgentsCmd extends anansi's mounted `agents` command so a single run
// installs both skills: anansi's (the original RunE) and hestia's, plus the
// project AGENTS.md for local installs in hestia projects.
func wrapAgentsCmd(c *cobra.Command) {
	orig := c.RunE
	c.Short = "Install the bundled hestia and anansi agent skills"
	c.Long = `Install the agent skills that ship with this binary: hestia's
(staged workflow, wire contract, codegen gates) and anansi's
(schema.json, migrations, codegen, QDSL).

Local (default) installs into the current project's git root under
.agents/skills so project-scoped agent tools load them automatically;
in hestia projects the AGENTS.md orientation file is written when absent.
--global installs into the user's agent skills directory instead.`
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if err := orig(cmd, args); err != nil {
			return err
		}
		global, _ := cmd.Flags().GetBool("global")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		if global {
			home, err := os.UserHomeDir()
			if err != nil {
				return fmt.Errorf("resolve home dir: %w", err)
			}
			return installSkillFS(hestiaskills.FS, filepath.Join(home, ".agents", "skills", "hestia"), dryRun)
		}
		root := gitRootOr(".")
		if err := installSkillFS(hestiaskills.FS, filepath.Join(root, ".agents", "skills", "hestia"), dryRun); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(root, "hestia.json")); err != nil {
			// Not a hestia project (e.g. a plain anansi one): the hestia
			// skill is installed, AGENTS.md is not.
			return nil
		}
		modPath := ""
		if cfg, err := readConfigStrict(root); err == nil {
			modPath = cfg.Module
		}
		// The mounted `agents` command writes the app orientation template;
		// library AGENTS.md comes from `hestia init --library`.
		return installAgentsMD(root, modPath, dryRun, false)
	}
}

// gitRootOr walks up from start looking for a .git directory and returns it,
// falling back to start when no repository is found.
func gitRootOr(start string) string {
	abs, err := filepath.Abs(start)
	if err != nil {
		return start
	}
	for {
		if fi, err := os.Stat(filepath.Join(abs, ".git")); err == nil && fi.IsDir() {
			return abs
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return start
		}
		abs = parent
	}
}
