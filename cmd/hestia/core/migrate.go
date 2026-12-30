package core

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/asaidimu/go-anansi/v8/cli"
	"github.com/spf13/cobra"
)

var (
	migrateCheck  bool
	migrateDryRun bool

	migrateSquashModule string
	migrateSquashDryRun bool
)

func init() {
	MigrateCmd.Flags().BoolVar(&migrateCheck, "check", false, "Write nothing and fail when migrations are out of date")
	MigrateCmd.Flags().BoolVar(&migrateDryRun, "dry-run", false, "Report what migrations would be generated without writing them")
	MigrateCmd.AddCommand(migrateSquashCmd)

	migrateSquashCmd.Flags().StringVar(&migrateSquashModule, "module", "", "Module that owns the collection's migrations (required in module-scoped projects)")
	migrateSquashCmd.Flags().BoolVar(&migrateSquashDryRun, "dry-run", false, "Report what would be squashed without writing anything")
}

// MigrateCmd normalizes schemas and generates per-module migrations.
var MigrateCmd = &cobra.Command{
	Use:   "migrate [module]",
	Short: "Normalize schemas and generate migrations",
	Long: `Normalizes service schemas and generates migrations in each module's own
migrations directory. With a module argument only that module is migrated;
without one every module is migrated.

In legacy projects (anansi.json / the "modules" list) this keeps the original
project-wide anansi migration behavior. In module-scoped projects every
module has its own schemas.lock.json and migrations/registry.go, and root
anansi.json schema path overrides are rejected.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if migrateCheck && migrateDryRun {
			return fmt.Errorf("--check and --dry-run cannot be combined: --check already writes nothing")
		}
		p, err := newProject(".", false)
		if err != nil {
			return err
		}

		if !p.Cfg.moduleScoped() {
			if len(args) > 0 {
				return fmt.Errorf("module-specific migrate requires the module-scoped layout (core_dir/modules_dir in hestia.json)")
			}
			cfg, err := p.anansiConfig()
			if err != nil {
				return err
			}
			hasSchemas, err := runGlobalMigrations(cfg, migrateCheck, migrateDryRun)
			if err != nil {
				return err
			}
			if !hasSchemas {
				fmt.Println("no schemas yet, nothing to migrate")
			}
			return nil
		}

		if len(args) == 1 {
			moduleDir, err := p.serviceModuleDir(args[0])
			if err != nil {
				return err
			}
			hasSchemas, err := p.migrateModule(moduleDir, migrateCheck, migrateDryRun)
			if err != nil {
				return err
			}
			if !hasSchemas {
				fmt.Printf("module %q has no schemas yet, nothing to migrate\n", args[0])
			}
			return nil
		}

		hasSchemas, err := p.migrateAllModules(migrateCheck, migrateDryRun)
		if err != nil {
			return err
		}
		if !hasSchemas {
			fmt.Println("no schemas yet, nothing to migrate")
		}
		return nil
	},
}

var migrateSquashCmd = &cobra.Command{
	Use:   "squash <collection>",
	Short: "Consolidate a collection's intermediate migrations",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		if !p.Cfg.moduleScoped() {
			cfg, err := p.anansiConfig()
			if err != nil {
				return err
			}
			return runAnansiSquash(cfg, args[0], migrateSquashDryRun)
		}
		if migrateSquashModule == "" {
			return fmt.Errorf("missing --module: use 'hestia migrate squash %s --module=<module>'", args[0])
		}
		moduleDir, err := p.serviceModuleDir(migrateSquashModule)
		if err != nil {
			return err
		}
		cfg, err := p.moduleAnansiConfig(moduleDir)
		if err != nil {
			return err
		}
		return runAnansiSquash(cfg, args[0], migrateSquashDryRun)
	},
}

// runGlobalMigrations runs anansi's project-wide migration generator for legacy
// projects. It reports whether any schemas were found; a project with no
// schemas yet is not an error.
func runGlobalMigrations(cfg *cli.Config, check, dryRun bool) (bool, error) {
	err := cli.GenerateMigrations(cfg, check, dryRun)
	if errors.Is(err, cli.ErrNoSchemas) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	return true, nil
}

// migrateModule runs anansi's migration generator for one module using that
// module's own schema glob, lockfile and migrations directory. It reports
// whether the module has any schemas.
func (p *Project) migrateModule(moduleDir string, check, dryRun bool) (bool, error) {
	hasSchemas := moduleHasSchemas(moduleDir)
	cfg, err := p.moduleAnansiConfig(moduleDir)
	if err != nil {
		return hasSchemas, err
	}
	if err := cli.GenerateMigrations(cfg, check, dryRun); err != nil {
		if errors.Is(err, cli.ErrNoSchemas) {
			return hasSchemas, nil
		}
		return hasSchemas, fmt.Errorf("module %q: %w", filepath.Base(moduleDir), err)
	}
	return hasSchemas, nil
}

// migrateAllModules migrates every module in a module-scoped project. In
// check mode every module is checked before returning, so CI reports all
// stale modules instead of failing on the first.
func (p *Project) migrateAllModules(check, dryRun bool) (bool, error) {
	modules := p.allModuleDirs()
	sort.Strings(modules)
	hasAny := false
	var errs []error
	for _, moduleDir := range modules {
		has, err := p.migrateModule(moduleDir, check, dryRun)
		if has {
			hasAny = true
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return hasAny, errors.Join(errs...)
	}
	return hasAny, nil
}

// runAnansiSquash delegates to anansi's own migrate squash command so the
// generated squash file and registry stay in lockstep with the pinned
// go-anansi version, using the module's configuration.
func runAnansiSquash(cfg *cli.Config, collection string, dryRun bool) error {
	for _, c := range cli.Commands(cli.Options{Config: func() (*cli.Config, error) { return cfg, nil }}) {
		if c.Name() != "migrate" {
			continue
		}
		for _, sub := range c.Commands() {
			if sub.Name() != "squash" || sub.RunE == nil {
				continue
			}
			sub.SilenceUsage = true
			if dryRun {
				if err := sub.Flags().Set("dry-run", "true"); err != nil {
					return err
				}
			}
			return sub.RunE(sub, []string{collection})
		}
	}
	return fmt.Errorf("anansi migrate squash command is unavailable")
}
