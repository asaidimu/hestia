package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var (
	// 'hestia add model'
	addModelEntity string

	// Deprecated 'hestia model new' spelling.
	modelNewModule  string
	modelNewService string
	modelNewEntity  string
)

func init() {
	addModelCmd.Flags().StringVar(&addModelEntity, "entity", "", "Singular entity name override (default: derived from <name>)")
	AddCmd.AddCommand(addModelCmd)

	modelNewCmd.Flags().StringVar(&modelNewModule, "module", "", "Module that owns the service (required)")
	modelNewCmd.Flags().StringVar(&modelNewService, "service", "", "Service to add the model to (inferred when the module has exactly one service)")
	modelNewCmd.Flags().StringVar(&modelNewEntity, "entity", "", "Singular entity name override (default: derived from <name>)")
	ModelCmd.AddCommand(modelNewCmd)
}

// AddModelCmd creates a schema and its generated Go model inside a service.
var addModelCmd = &cobra.Command{
	Use:   "model <module> <service> <name>",
	Short: "Add a schema and its generated Go model to a service",
	Long: `Creates <service>/model/<name>.schema.json and generates its Go model
with the project's anansi configuration.

When the module has exactly one service the <service> positional may be
omitted: hestia add model <module> <name>.`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 2 && len(args) != 3 {
			return fmt.Errorf("requires <module> <service> <name>, or <module> <name> when the module has exactly one service")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) < 2 {
			return fmt.Errorf("requires <module> <service> <name>, or <module> <name> when the module has exactly one service")
		}
		service, name := "", args[1]
		if len(args) == 3 {
			service, name = args[1], args[2]
		}
		return runAddModel(args[0], service, name, addModelEntity)
	},
}

// ModelCmd holds the deprecated noun-first spellings. It is hidden so the
// canonical verb-first tree is what --help shows; its subcommands forward to
// their canonical replacements with a deprecation warning.
var ModelCmd = &cobra.Command{
	Use:    "model",
	Short:  "Deprecated spellings for service model creation",
	Hidden: true,
}

// modelNewCmd is the deprecated 'hestia model new <name> --module=<module>'.
var modelNewCmd = &cobra.Command{
	Use:   "new <name>",
	Short: "Add a schema and its generated Go model to a service (deprecated: use 'hestia add model')",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		warnDeprecated("hestia model new", "hestia add model <module> <service> <name>")
		if modelNewModule == "" {
			return fmt.Errorf("missing --module: use 'hestia add model <module> <service> <name>'")
		}
		return runAddModel(modelNewModule, modelNewService, args[0], modelNewEntity)
	},
}

// runAddModel resolves the module (and, when omitted, the module's only
// service), writes the stub schema and generates its Go model. It is the
// single model-creation path for 'hestia add model' and the deprecated
// 'hestia model new'.
func runAddModel(module, service, name, entity string) error {
	p, err := newProject(".", false)
	if err != nil {
		return err
	}
	moduleDir, err := p.serviceModuleDir(module)
	if err != nil {
		return err
	}
	if service == "" {
		if service, err = p.resolveServiceName(moduleDir, module); err != nil {
			return err
		}
	}
	serviceDir := filepath.Join(moduleDir, service)
	if info, err := os.Stat(serviceDir); err != nil || !info.IsDir() {
		return fmt.Errorf("service %q not found in module %q at %s", service, module, serviceDir)
	}

	if entity == "" {
		entity = singularize(name)
	}
	schemaPath, err := p.createServiceModel(filepath.Join(serviceDir, "model"), name, entity)
	if err != nil {
		return err
	}
	fmt.Printf("Created schema %s in service %q of module %q\n", schemaPath, service, module)
	fmt.Println("Next: run `hestia sync` to generate its migration and keep the project in step.")
	return nil
}

// resolveServiceName infers the service a model belongs to when it was not
// named explicitly: the module's only service.
func (p *Project) resolveServiceName(moduleDir, module string) (string, error) {
	services, err := p.moduleServiceNames(moduleDir)
	if err != nil {
		return "", fmt.Errorf("discover services in module %q: %w", module, err)
	}
	switch len(services) {
	case 0:
		return "", fmt.Errorf("module %q has no services: create one first with 'hestia add service %s <service>'", module, module)
	case 1:
		return services[0], nil
	default:
		return "", fmt.Errorf("module %q has multiple services (%s): pass the service as 'hestia add model %s <service> <name>'", module, strings.Join(services, ", "), module)
	}
}

// createServiceModel writes a stub schema for a service model and generates
// its Go model with the project's anansi configuration. It is the single
// model-creation path shared by 'add service' and 'add model'.
func (p *Project) createServiceModel(modelDir, name, entity string) (string, error) {
	if err := os.MkdirAll(modelDir, 0755); err != nil {
		return "", fmt.Errorf("create %s: %w", modelDir, err)
	}
	schemaPath := filepath.Join(modelDir, name+".schema.json")
	if _, err := os.Stat(schemaPath); err == nil {
		return "", fmt.Errorf("model %q already exists at %s", name, schemaPath)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("stat %s: %w", schemaPath, err)
	}
	if err := writeStubSchema(schemaPath, entity); err != nil {
		return "", err
	}
	if err := generateModel(p, schemaPath); err != nil {
		return "", err
	}
	return schemaPath, nil
}
