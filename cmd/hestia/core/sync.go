package core

import (
	"errors"
	"fmt"

	"github.com/asaidimu/go-anansi/v8/cli"
	"github.com/spf13/cobra"
)

var (
	syncCheck  bool
	syncDryRun bool
)

func init() {
	SyncCmd.Flags().BoolVar(&syncCheck, "check", false, "Write nothing and fail if the migrations are out of date (for CI)")
	SyncCmd.Flags().BoolVar(&syncDryRun, "dry-run", false, "Report what migrations and models would be generated without writing them")
}

// @note #tool-20261203-001 todo : sync --check covers migrations only
// @priority medium
// @tags #tooling #ci
// @author claude
// @see #tool-20261029-002
//
// anansi has no check mode for code generation, so `hestia sync --check` verifies that migrations are current
// but cannot tell whether the generated models, service registrations or module registry are stale. CI that
// needs that has to regenerate and run `git diff --exit-code`. Fix upstream first (a --check for `codegen golang`
// that compares output without writing, and a cli.GenerateGo variant that reports drift), then include models
// in the check; service wiring and the module registry would need the same in hestia's own generators.

// SyncCmd runs the whole schema-to-service pipeline in dependency order, so a
// schema change needs one command instead of one tool per step.
var SyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Bring migrations, models, service registrations and the module registry up to date",
	Long: `Runs, in order, everything that follows from a change to a schema:

  1. migrations           hestia migrate (all modules)
  2. models               hestia codegen golang
  3. service wiring       hestia service generate --all
  4. module registry      hestia generate modules

Models come before service wiring because the generated registrations
refer to the model types. Settings come from hestia.json, with generator
options in an anansi.json applied on top.

With --check nothing is written and the command fails when any module's
migrations are out of date, so CI can gate on it. Only the migrations are
checked: anansi has no check mode for code generation yet. With --dry-run
the migration and model steps report what they would do and the later
steps are skipped.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if syncCheck && syncDryRun {
			return errors.New("--check and --dry-run cannot be combined: --check already writes nothing")
		}
		// Arguments are valid from here on: a failure is a result, not a usage
		// error, and must not be buried under the help text.
		cmd.SilenceUsage = true

		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		cfg, err := p.anansiConfig()
		if err != nil {
			return err
		}

		step("migrations")
		var hasSchemas bool
		if p.Cfg.moduleScoped() {
			hasSchemas, err = p.migrateAllModules(syncCheck, syncDryRun)
		} else {
			hasSchemas, err = runGlobalMigrations(cfg, syncCheck, syncDryRun)
		}
		if err != nil {
			return fmt.Errorf("sync: migrations: %w", err)
		}
		if !hasSchemas {
			// A fresh project has none yet; services without models still need wiring.
			fmt.Println("no schemas yet, nothing to migrate")
		}
		if syncCheck {
			if hasSchemas {
				fmt.Println("migrations are up to date (models and service wiring are not checked)")
			}
			return nil
		}

		if hasSchemas {
			step("models")
			if err := cli.GenerateGo(cfg, syncDryRun); err != nil {
				if !errors.Is(err, cli.ErrNoSchemas) {
					return fmt.Errorf("sync: models: %w", err)
				}
			}
			if !syncDryRun {
				if err := p.renameGeneratedModels(); err != nil {
					return fmt.Errorf("sync: models: %w", err)
				}
			}
		}
		if syncDryRun {
			fmt.Println("dry run: service wiring and the module registry were not touched")
			return nil
		}

		step("service wiring")
		if err := p.regenerateAllServices(); err != nil {
			if !errors.Is(err, errNoModules) {
				return fmt.Errorf("sync: service wiring: %w", err)
			}
			fmt.Println("no modules yet, nothing to wire")
		}

		step("module registry")
		if err := p.genModuleRegistry(); err != nil {
			return fmt.Errorf("sync: module registry: %w", err)
		}
		return nil
	},
}

func step(name string) {
	fmt.Printf("==> %s\n", name)
}
