package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var (
	modelNewModule  string
	modelNewService string
	modelNewEntity  string
)

func init() {
	modelNewCmd.Flags().StringVar(&modelNewModule, "module", "", "Module that owns the service (required)")
	modelNewCmd.Flags().StringVar(&modelNewService, "service", "", "Service to add the model to (inferred when the module has exactly one service)")
	modelNewCmd.Flags().StringVar(&modelNewEntity, "entity", "", "Singular entity name override (default: derived from <name>)")
	ModelCmd.AddCommand(modelNewCmd)
}

// ModelCmd groups commands that create and maintain service models.
var ModelCmd = &cobra.Command{
	Use:   "model",
	Short: "Create and manage service models",
}

var modelNewCmd = &cobra.Command{
	Use:   "new <name>",
	Short: "Create a schema and generate its Go model in a service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		name := args[0]
		if modelNewModule == "" {
			return fmt.Errorf("missing --module: use 'hestia model new %s --module=<module>'", name)
		}
		moduleDir, err := p.serviceModuleDir(modelNewModule)
		if err != nil {
			return err
		}

		service := modelNewService
		if service == "" {
			services, err := p.moduleServiceNames(moduleDir)
			if err != nil {
				return fmt.Errorf("discover services in module %q: %w", modelNewModule, err)
			}
			switch len(services) {
			case 0:
				return fmt.Errorf("module %q has no services: create one first with 'hestia service new %s <service>'", modelNewModule, modelNewModule)
			case 1:
				service = services[0]
			default:
				return fmt.Errorf("module %q has multiple services (%s): pass --service=<service>", modelNewModule, strings.Join(services, ", "))
			}
		}
		serviceDir := filepath.Join(moduleDir, service)
		if info, err := os.Stat(serviceDir); err != nil || !info.IsDir() {
			return fmt.Errorf("service %q not found in module %q at %s", service, modelNewModule, serviceDir)
		}

		entity := modelNewEntity
		if entity == "" {
			entity = singularize(name)
		}
		schemaPath, err := p.createServiceModel(filepath.Join(serviceDir, "model"), name, entity)
		if err != nil {
			return err
		}
		fmt.Printf("Created schema %s in service %q of module %q\n", schemaPath, service, modelNewModule)
		fmt.Println("Next: run `hestia sync` to generate its migration and keep the project in step.")
		return nil
	},
}

// createServiceModel writes a stub schema for a service model and generates
// its Go model with the project's anansi configuration. It is the single
// model-creation path shared by `service new --model` and `model new`.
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
