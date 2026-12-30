package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/asaidimu/hestia/cmd/hestia/core/gen"
)

var (
	scaffoldModuleFeature   bool
	scaffoldModuleTargetCmd string
	scaffoldModuleCore      bool // deprecated no-op: core is the default
)

func init() {
	scaffoldModuleCmd.Flags().BoolVar(&scaffoldModuleFeature, "feature", false, "Create an opt-in feature module under modules_dir instead of a default core module")
	scaffoldModuleCmd.Flags().StringVar(&scaffoldModuleTargetCmd, "cmd", "", "Command to attach a feature module to (defaults to the only command when there is exactly one)")
	scaffoldModuleCmd.Flags().BoolVar(&scaffoldModuleCore, "core", false, "Deprecated: core modules are now the default")
	_ = scaffoldModuleCmd.Flags().MarkDeprecated("core", "core modules are now the default; use --feature for an opt-in feature module")
	AddCmd.AddCommand(scaffoldModuleCmd)
}

var scaffoldModuleCmd = &cobra.Command{
	Use:   "module <module-name> [feature-name]",
	Short: "Add a new module",
	Long: `Scaffolds a self-contained module with a stub service. The module owns
its migrations under <module>/migrations/; run 'hestia sync' (or
'hestia migrate <module>') to generate them from the module's service schemas.

By default the module is created as a core module under core_dir, loaded by
every command. With --feature it is created as an opt-in feature module under
modules_dir and attached to a command via --cmd (or the only command when the
project has exactly one).`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		if p.isHestia() {
			return nil
		}
		modName := args[0]
		featureName := modName
		if len(args) >= 2 {
			featureName = args[1]
		}

		isFeature := scaffoldModuleFeature
		target := p.coreDir()
		if isFeature {
			target = p.modulesDir()
		}

		attachCmd := ""
		if isFeature {
			commandNames := make([]string, 0, len(p.Cfg.Commands))
			for name := range p.Cfg.Commands {
				commandNames = append(commandNames, name)
			}
			sort.Strings(commandNames)
			switch {
			case scaffoldModuleTargetCmd != "":
				if _, ok := p.Cfg.Commands[scaffoldModuleTargetCmd]; !ok {
					return fmt.Errorf("unknown command %q (create it first with 'hestia add cmd %s')", scaffoldModuleTargetCmd, scaffoldModuleTargetCmd)
				}
				attachCmd = scaffoldModuleTargetCmd
			case len(commandNames) == 1:
				attachCmd = commandNames[0]
			case len(commandNames) == 0:
				return fmt.Errorf("no commands configured: add one with 'hestia add cmd <name>' or create a core module without --feature")
			default:
				return fmt.Errorf("multiple commands configured (%s): pass --cmd <command> to attach feature module %q", strings.Join(commandNames, ", "), modName)
			}
		} else if scaffoldModuleTargetCmd != "" {
			return fmt.Errorf("--cmd only applies to --feature modules: core modules are loaded by every command")
		}

		modDir := filepath.Join(p.Root, target, modName)
		featureDir := filepath.Join(modDir, featureName)

		if _, err := os.Stat(modDir); err == nil {
			return fmt.Errorf("module %q already exists at %s", modName, modDir)
		}

		if err := os.MkdirAll(filepath.Join(featureDir, "model"), 0755); err != nil {
			return fmt.Errorf("create service model directory: %w", err)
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
		if err := writeFile(filepath.Join(featureDir, "handler.go"), scaffoldHandler(modName, featureName)); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(featureDir, "model.go"), scaffoldModel(featureName)); err != nil {
			return err
		}

		if err := gen.Generate(featureDir); err != nil {
			return fmt.Errorf("generate initial registrations for %s: %w", featureName, err)
		}
		if seeded, err := gen.SeedSanitization(featureDir); err != nil {
			return fmt.Errorf("seed sanitization.go for %s: %w", featureName, err)
		} else if seeded {
			fmt.Printf("Generated sanitization.go (seed) for %q\n", featureName)
		}
		if err := p.refreshCollector(modDir); err != nil {
			return err
		}

		if isFeature {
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
			fmt.Printf("Attached feature module %q to command %q\n", modName, attachCmd)
		}

		kind := "core"
		if isFeature {
			kind = "feature"
		}
		fmt.Printf("Scaffolded %s module %q at %s\n", kind, modName, modDir)
		if err := p.genModuleRegistry(); err != nil {
			return err
		}
		return nil
	},
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content+"\n"), 0644)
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

func scaffoldHandler(modName, featureName string) string {
	t := gen.Title(featureName)
	return fmt.Sprintf(`package %s

import (
	"context"

	"github.com/asaidimu/hestia/core/abstract"
)

// %sService is the service for the %s domain. Add message handlers as methods
// and annotate them with @hestia.register to have registrations.go and
// policies.go generated by 'hestia service generate'.
type %sService struct {
	store *%sStore
}

func New%sService(rt abstract.Container) (*%sService, error) {
	return &%sService{store: New%sStore()}, nil
}

// Ping answers a liveness check.
//
// @hestia.register(
//   name="%s:%s:ping:check",
//   intent="read",
//   rule="authenticated",
//   description="Ping",
// )
func (s *%sService) Ping(ctx context.Context, msg abstract.Message, input *%sPingInput) (*%sPingResult, error) {
	return &%sPingResult{Pong: true}, nil
}
`,
		featureName, t, featureName,
		t, t, t, t, t, t,
		modName, featureName,
		t, t, t, t,
	)
}

func scaffoldModel(featureName string) string {
	t := gen.Title(featureName)
	return fmt.Sprintf(`package %s

import (
	"github.com/asaidimu/go-anansi/v8/core/document"
)

// %sStore is the feature's storage. Replace with a real persistence model
// (see core/system/<feature>/model for the pattern).
type %sStore struct{}

func New%sStore() *%sStore {
	return &%sStore{}
}

// %sPingInput binds the ping request.
type %sPingInput struct {
	Message string `+"`input:\"payload.message\"`"+`
}

// %sPingResult is the ping response. It embeds document.DocumentModel so it
// can be returned from a dispatch.HandleDocument handler.
type %sPingResult struct {
	document.DocumentModel
	Pong bool
}
`, featureName, t, t, t, t, t, t, t, t, t)
}
