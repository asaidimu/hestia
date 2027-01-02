package core

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var addModuleTargetCmd string

func init() {
	addModuleCmd.Flags().StringVar(&addModuleTargetCmd, "cmd", "", "Attach as an opt-in module under modules_dir and load it for this command (default: a core module under core_dir, loaded by every command)")
	AddCmd.AddCommand(addModuleCmd)
}

var addModuleCmd = &cobra.Command{
	Use:   "module <module-name>",
	Short: "Add a new module",
	Long: `Scaffolds a self-contained module: module.go, a migrations registry
placeholder and the service collectors. Add its services with 'hestia add
service <module> <service>' and their models with 'hestia add model'; run
'hestia sync' (or 'hestia migrate <module>') to generate migrations from the
module's service schemas.

By default the module is a core module under core_dir, loaded by every
command. With --cmd it is created under modules_dir as an opt-in module and
attached to that command's uses list.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		if p.isHestia() {
			return nil
		}
		modName := args[0]

		attachCmd := ""
		if addModuleTargetCmd != "" {
			if p.isLibrary() {
				return fmt.Errorf("this project has no commands (library layout); modules are consumed directly via SetupConfig.Modules")
			}
			if _, ok := p.Cfg.Commands[addModuleTargetCmd]; !ok {
				return fmt.Errorf("unknown command %q (create it first with 'hestia add cmd %s')", addModuleTargetCmd, addModuleTargetCmd)
			}
			attachCmd = addModuleTargetCmd
		}

		target := p.coreDir()
		if attachCmd != "" {
			target = p.modulesDir()
		}

		modDir := filepath.Join(p.Root, target, modName)
		if _, err := os.Stat(modDir); err == nil {
			return fmt.Errorf("module %q already exists at %s", modName, modDir)
		}

		migrationsDir := filepath.Join(modDir, "migrations")
		if err := os.MkdirAll(migrationsDir, 0755); err != nil {
			return fmt.Errorf("create %s: %w", migrationsDir, err)
		}
		if err := writeFile(filepath.Join(migrationsDir, "registry.go"), scaffoldMigrationsRegistry(modName)); err != nil {
			return err
		}

		migrationsImport := p.moduleImport(modDir) + "/migrations"
		if err := writeFile(filepath.Join(modDir, "module.go"), scaffoldModule(modName, migrationsImport)); err != nil {
			return err
		}

		// The collectors tolerate a module with no services yet: services.go
		// and gen_sanitization.go are generated empty and repopulated by
		// every 'hestia add service'.
		if err := p.refreshCollector(modDir); err != nil {
			return err
		}

		// Library projects: every module is a published unit, so it ships
		// with a README (consumer wire-up, layout, ownership) and a package
		// doc. App-internal modules get none — they are not consumed
		// outside the project.
		if p.isLibrary() {
			if err := writeModuleDocs(modDir, modName, p.modPath); err != nil {
				return err
			}
		}

		if attachCmd != "" {
			cc := p.Cfg.Commands[attachCmd]
			already := false
			for _, u := range cc.Uses {
				if u == modName {
					already = true
					break
				}
			}
			if !already {
				cc.Uses = append(cc.Uses, modName)
				p.Cfg.Commands[attachCmd] = cc
				if err := writeConfig(p.Root, p.Cfg); err != nil {
					return err
				}
			}
			fmt.Printf("Attached module %q to command %q\n", modName, attachCmd)
		}

		kind := "core"
		if p.isLibrary() {
			kind = "library"
		} else if attachCmd != "" {
			kind = "opt-in"
		}
		fmt.Printf("Scaffolded %s module %q at %s\n", kind, modName, modDir)
		fmt.Println("Next: add a service with 'hestia add service <module> <service>'")
		if err := p.genModuleRegistry(); err != nil {
			return err
		}
		return nil
	},
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content+"\n"), 0644)
}

// writeModuleDocs writes a module's README.md and doc.go. importPath is the
// module package's full Go import path, relDir its path relative to the
// project root (for the test invocation).
func writeModuleDocs(modDir, modName, modulePath string) error {
	importPath := modulePath + "/" + filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(modDir)), filepath.Base(modDir)))
	relDir := filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(modDir)), filepath.Base(modDir)))

	readme := fmt.Sprintf(`# %s

A reusable hestia module, consumed by applications via hestia.SetupConfig.Modules.

## What it provides

<!-- Describe the domain this module covers: entities, operations, policies. -->

## Layout

| Path | Meaning | Owner |
|---|---|---|
| module.go | module lifecycle: Name, Migrate, Setup, Capabilities | you |
| migrations/ | migration registry and lockfile (hestia sync) | generated |
| <service>/handler.go | annotated @hestia.register message handlers | you |
| <service>/service.go | service struct and constructor | you |
| <service>/registrations.go, policies.go | message and policy wiring | generated |
| <service>/sanitization.go | sensitive-field mask policies | you (seeded once) |
| <service>/model/*.schema.json | collection schemas | you |
| <service>/model/*.model.go | generated Go types | generated |

## Wire-up

Applications import this module and pass it to the kernel:

    import %[1]s %[2]q

    app, err := hestia.Setup(hestia.SetupConfig{
        // ...
        Modules: []hestia.Module{%[1]s.New()},
    })

Its migrations run automatically at the consumer's boot via Module.Migrate.
Messages follow %[3]s:<service>:<scope>:<action> — exactly four segments.

## Developing

    hestia add service %[3]s <service>
    hestia add model %[3]s <service> <name>
    hestia sync
    go test ./%[4]s/...
`, modName, importPath, modName, relDir)
	readmePath := filepath.Join(modDir, "README.md")
	if err := os.WriteFile(readmePath, []byte(readme), 0644); err != nil {
		return fmt.Errorf("write %s: %w", readmePath, err)
	}
	fmt.Printf("Wrote %s\n", readmePath)

	doc := fmt.Sprintf(`// Package %[1]s is a reusable hestia module (see README.md in this
// directory). Consuming applications wire it via hestia.SetupConfig.Modules.
package %[1]s
`, modName)
	docPath := filepath.Join(modDir, "doc.go")
	if err := os.WriteFile(docPath, []byte(doc), 0644); err != nil {
		return fmt.Errorf("write %s: %w", docPath, err)
	}
	fmt.Printf("Wrote %s\n", docPath)
	return nil
}

// scaffoldModule renders a module.go. When migrationsImport is provided (the
// module-scoped layout) the module implements Migrate by delegating to its
// own migrations package; without it BaseModule's no-op Migrate is used.
func scaffoldModule(modName string, migrationsImport ...string) string {
	if len(migrationsImport) == 0 || migrationsImport[0] == "" {
		return fmt.Sprintf(`package %s

import (
	"context"

	"github.com/asaidimu/hestia/core/abstract"
	module "github.com/asaidimu/hestia/core/runtime/module"
)

type Module struct {
	module.BaseModule
}

func New() *Module {
	return &Module{}
}

func (m Module) Name() string { return %q }

func (m Module) Setup(ctx context.Context, rt abstract.Container) error {
	return RegisterServices(rt)
}

func (m Module) Capabilities(rt abstract.Container) ([]abstract.Capability, error) {
	regs, err := CollectServiceRegistrations(rt)
	if err != nil {
		return nil, err
	}
	return []abstract.Capability{
		{Name: %q, Messages: regs},
	}, nil
}
`, modName, modName, modName)
	}
	return fmt.Sprintf(`package %s

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/hestia/core/abstract"
	module "github.com/asaidimu/hestia/core/runtime/module"
	%q
)

type Module struct {
	module.BaseModule
}

func New() *Module {
	return &Module{}
}

func (m Module) Name() string { return %q }

func (m Module) Migrate(ctx context.Context, p base.Persistence) error {
	return migrations.Apply(ctx, p)
}

func (m Module) Setup(ctx context.Context, rt abstract.Container) error {
	return RegisterServices(rt)
}

func (m Module) Capabilities(rt abstract.Container) ([]abstract.Capability, error) {
	regs, err := CollectServiceRegistrations(rt)
	if err != nil {
		return nil, err
	}
	return []abstract.Capability{
		{Name: %q, Messages: regs},
	}, nil
}
`, modName, migrationsImport[0], modName, modName)
}

// scaffoldMigrationsRegistry writes the placeholder migrations package for a
// newly scaffolded module. The first `hestia migrate <module>` overwrites it
// with the generated migration registry.
func scaffoldMigrationsRegistry(modName string) string {
	return fmt.Sprintf(`// Package migrations holds the schema migrations for module %q.
//
// This placeholder is replaced by the generated registry when the module's
// schemas are migrated with hestia migrate (or hestia sync).
package migrations

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
)

// Apply applies the module's pending migrations.
func Apply(ctx context.Context, p base.Persistence) error {
	return nil
}
`, modName)
}
