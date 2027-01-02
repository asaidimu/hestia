package core

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var RemoveCmd = &cobra.Command{
	Use:   "remove",
	Short: "Remove project components",
}

func init() {
	RemoveCmd.AddCommand(removeModuleCmd)
	RemoveCmd.AddCommand(removeServiceCmd)
	RemoveCmd.AddCommand(removeModelCmd)
}

var removeModuleCmd = &cobra.Command{
	Use:   "module <module-name>",
	Short: "Remove a module",
	Long: `Deletes the module directory (from core_dir or modules_dir),
removes it from every command's uses list, and regenerates the
module registry.`,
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

		removed := false
		for _, dir := range []string{p.coreDir(), p.modulesDir()} {
			modDir := filepath.Join(p.Root, dir, modName)
			if _, err := os.Stat(modDir); os.IsNotExist(err) {
				continue
			}
			if err := os.RemoveAll(modDir); err != nil {
				return fmt.Errorf("remove %s: %w", modDir, err)
			}
			fmt.Printf("Removed module %q from %s\n", modName, dir)
			removed = true
		}
		if !removed {
			return fmt.Errorf("module %q not found under %s or %s", modName, p.coreDir(), p.modulesDir())
		}

		// Strip from every command's uses list.
		for cmdName, cc := range p.Cfg.Commands {
			var kept []string
			for _, u := range cc.Uses {
				if u != modName {
					kept = append(kept, u)
				}
			}
			cc.Uses = kept
			p.Cfg.Commands[cmdName] = cc
		}
		if err := writeConfig(p.Root, p.Cfg); err != nil {
			return err
		}

		if err := p.genModuleRegistry(); err != nil {
			return err
		}
		return nil
	},
}

var removeServiceCmd = &cobra.Command{
	Use:   "service <module> <service>",
	Short: "Remove a service",
	Long: `Deletes the service directory (handler, service wiring, models and all)
and regenerates the module's service collectors. The schemas the service
owned are gone with it, so run 'hestia sync' afterwards to bring migrations
and generated models back in step.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		moduleDir, err := p.serviceModuleDir(args[0])
		if err != nil {
			return err
		}
		serviceDir := filepath.Join(moduleDir, args[1])
		if _, err := os.Stat(serviceDir); os.IsNotExist(err) {
			return fmt.Errorf("service %q not found in module %q at %s", args[1], args[0], serviceDir)
		}
		if err := os.RemoveAll(serviceDir); err != nil {
			return fmt.Errorf("remove %s: %w", serviceDir, err)
		}
		fmt.Printf("Removed service %q from module %q\n", args[1], args[0])
		if err := p.refreshCollector(moduleDir); err != nil {
			return err
		}
		fmt.Println("Next: run `hestia sync` to update migrations and the generated models.")
		return nil
	},
}

var removeModelCmd = &cobra.Command{
	Use:   "model <module> <service> <name>",
	Short: "Remove a service model",
	Long: `Deletes the model's schema and generated Go model from the service.

When the module has exactly one service the <service> positional may be
omitted: hestia remove model <module> <name>.

Dropping the collection's schema is a schema change, so run 'hestia sync'
afterwards to update migrations and the remaining generated code.`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 2 && len(args) != 3 {
			return fmt.Errorf("requires <module> <service> <name>, or <module> <name> when the module has exactly one service")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		moduleDir, err := p.serviceModuleDir(args[0])
		if err != nil {
			return err
		}
		service, name := "", args[1]
		if len(args) == 3 {
			service, name = args[1], args[2]
		} else {
			if service, err = p.resolveServiceName(moduleDir, args[0]); err != nil {
				return err
			}
		}
		serviceDir := filepath.Join(moduleDir, service)
		if info, err := os.Stat(serviceDir); err != nil || !info.IsDir() {
			return fmt.Errorf("service %q not found in module %q at %s", service, args[0], serviceDir)
		}
		modelDir := filepath.Join(serviceDir, "model")

		schemaPath := filepath.Join(modelDir, name+".schema.json")
		if _, err := os.Stat(schemaPath); os.IsNotExist(err) {
			return fmt.Errorf("model %q not found in service %q at %s", name, service, schemaPath)
		}
		if err := os.Remove(schemaPath); err != nil {
			return fmt.Errorf("remove %s: %w", schemaPath, err)
		}
		fmt.Printf("Removed schema %s from service %q of module %q\n", filepath.ToSlash(schemaPath), service, args[0])

		// The generated model goes with the schema.
		generatedPath := filepath.Join(modelDir, name+".model.go")
		if _, err := os.Stat(generatedPath); err == nil {
			if err := os.Remove(generatedPath); err != nil {
				return fmt.Errorf("remove %s: %w", generatedPath, err)
			}
			fmt.Printf("Removed generated model %s\n", filepath.ToSlash(generatedPath))
		}

		fmt.Println("Next: run `hestia sync` to update migrations and the remaining generated models.")
		return nil
	},
}
