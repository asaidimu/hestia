package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/asaidimu/go-anansi/v8/cli"
	"github.com/spf13/cobra"

	"github.com/asaidimu/hestia/cmd/hestia/core/gen"
)

// ServiceCmd scaffolds and manages services inside modules.
var ServiceCmd = &cobra.Command{
	Use:   "service",
	Short: "Scaffold and manage services inside a module",
}

var serviceNewEntity string
var serviceNewModel bool
var serviceGenerateAll bool

func init() {
	serviceNewCmd.Flags().StringVar(&serviceNewEntity, "entity", "", "Singular entity name override (default: derived from <name>)")
	serviceNewCmd.Flags().BoolVar(&serviceNewModel, "model", true, "Generate a persisted model package (schema + codegen); disable for model-less services")
	serviceGenerateCmd.Flags().BoolVar(&serviceGenerateAll, "all", false, "Regenerate every module's services and their collectors")
	ServiceCmd.AddCommand(serviceNewCmd)
	ServiceCmd.AddCommand(serviceGenerateCmd)
}

var serviceNewCmd = &cobra.Command{
	Use:   "new <module> <name>",
	Short: "Scaffold a new service inside a module",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}
		module, name := args[0], args[1]

		moduleDir, err := p.serviceModuleDir(module)
		if err != nil {
			return err
		}

		serviceDir := filepath.Join(moduleDir, name)
		if _, err := os.Stat(serviceDir); err == nil {
			return fmt.Errorf("service %q already exists at %s", name, serviceDir)
		}

		entity := serviceNewEntity
		if entity == "" {
			entity = singularize(name)
		}

		if err := os.MkdirAll(serviceDir, 0755); err != nil {
			return fmt.Errorf("create %s: %w", serviceDir, err)
		}

		modelImport := p.moduleImport(serviceDir) + "/model"
		if serviceNewModel {
			modelDir := filepath.Join(serviceDir, "model")
			if _, err := p.createServiceModel(modelDir, name, entity); err != nil {
				return err
			}
		}

		servicePath := filepath.Join(serviceDir, "service.go")
		if err := writeService(servicePath, name, entity, serviceNewModel, modelImport); err != nil {
			return err
		}

		if err := gen.Generate(serviceDir); err != nil {
			return fmt.Errorf("generate initial registrations for %s: %w", name, err)
		}
		fmt.Printf("Generated registrations.go and policies.go for %q\n", name)
		if seeded, err := gen.SeedSanitization(serviceDir); err != nil {
			return fmt.Errorf("seed sanitization.go for %s: %w", name, err)
		} else if seeded {
			fmt.Printf("Generated sanitization.go (seed) for %q\n", name)
		}

		fmt.Printf("Scaffolded service %q in module %q at %s\n", name, module, serviceDir)
		if err := p.refreshCollector(moduleDir); err != nil {
			return err
		}
		if serviceNewModel {
			fmt.Println("Next: run `hestia sync` to generate its migration and keep the project in step.")
		}
		return nil
	},
}

var serviceGenerateCmd = &cobra.Command{
	Use:   "generate <module> <name>",
	Short: "Regenerate registrations.go and policies.go for a service",
	Args: func(cmd *cobra.Command, args []string) error {
		if serviceGenerateAll && len(args) != 0 {
			return fmt.Errorf("'generate --all' takes no arguments")
		}
		if !serviceGenerateAll && len(args) != 2 {
			return fmt.Errorf("requires exactly <module> <name>, or --all")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := newProject(".", false)
		if err != nil {
			return err
		}

		if serviceGenerateAll {
			return p.regenerateAllServices()
		}

		module, name := args[0], args[1]
		moduleDir, err := p.serviceModuleDir(module)
		if err != nil {
			return err
		}
		dir := filepath.Join(moduleDir, name)
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("service %q not found at %s", name, dir)
		}
		if err := gen.Generate(dir); err != nil {
			return fmt.Errorf("generate %s: %w", name, err)
		}
		fmt.Printf("Generated registrations.go and policies.go for %q\n", name)
		if seeded, err := gen.SeedSanitization(dir); err != nil {
			return fmt.Errorf("seed sanitization.go for %s: %w", name, err)
		} else if seeded {
			fmt.Printf("Generated sanitization.go (seed) for %q\n", name)
		}

		return p.refreshCollector(moduleDir)
	},
}

// errNoModules is returned when a project has no modules to regenerate.
var errNoModules = errors.New("no modules found")

// regenerateAllServices regenerates registrations.go, policies.go and the
// sanitization seed for every service in every module, then each module's
// collectors. It is `service generate --all`, shared with `hestia sync`.
func (p *Project) regenerateAllServices() error {
	modules := p.allModuleDirs()
	if len(modules) == 0 {
		return errNoModules
	}
	for _, moduleDir := range modules {
		entries, err := os.ReadDir(moduleDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
				continue
			}
			if _, err := os.Stat(filepath.Join(moduleDir, e.Name(), "registrations.go")); err != nil {
				continue
			}
			dir := filepath.Join(moduleDir, e.Name())
			if err := gen.Generate(dir); err != nil {
				return fmt.Errorf("generate %s: %w", e.Name(), err)
			}
			fmt.Printf("Generated registrations.go and policies.go for %q\n", e.Name())
			if seeded, err := gen.SeedSanitization(dir); err != nil {
				return fmt.Errorf("seed sanitization.go for %s: %w", e.Name(), err)
			} else if seeded {
				fmt.Printf("Generated sanitization.go (seed) for %q\n", e.Name())
			}
		}
		if err := p.refreshCollector(moduleDir); err != nil {
			return err
		}
	}
	return nil
}

func singularize(s string) string {
	if s == "" {
		return s
	}
	switch {
	case strings.HasSuffix(s, "ies") && len(s) > 3:
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "ss"):
		return s
	case strings.HasSuffix(s, "us"):
		return s
	case strings.HasSuffix(s, "is"):
		return s
	case strings.HasSuffix(s, "s") && len(s) > 1:
		return s[:len(s)-1]
	}
	return s
}

func writeStubSchema(path, entity string) error {
	content := fmt.Sprintf(`{
  "fields": {
    "name": { "name": "name", "required": true, "type": "string" }
  },
  "name": "_%s_",
  "version": "1.0.0"
}
`, entity)
	return os.WriteFile(path, []byte(content), 0644)
}

// @note #tool-20261029-003 issue : service new and anansi codegen write the same *.model.go with different options
// @priority medium
// @tags #tooling #codegen
// @author claude
// @see #tool-20261029-001
// @see #tool-20261029-006
// @status resolved
// service new now calls cli.GenerateGo with the project's configuration (derived from hestia.json, plus any anansi.json), so it and hestia codegen golang cannot disagree. The generated file is byte-identical to the previous hard-coded generator's output (diffed on a scaffolded project). Correction to this note: the ^_(.+)_$ -> System rule is hestia's convention for every service (the service template refers to model.SystemX), not something specific to hestia's own schemas; it is part of the derived configuration.
//
// generateModel (used by `service new --model`) builds golang.GeneratorConfig from fixed values: PackageName "model", NameRules ^_(.+)_$ -> System (hestia's own convention for _user_-style system schemas), DefaultTagConfig, no Mode and no ScopedPackages. `anansi codegen golang` (RunGoGen) reads tags, scoped, name_rules and mode from anansi.json, derives the package name from the directory, and writes the same <schema>.model.go next to the schema.
// With a non-default anansi.json the next codegen run rewrites what service new produced (churn, possibly different type names), and user projects inherit the System rule meant for hestia's own schemas. Fix: one entry point (the embedded codegen, #tool-20261029-001) driven by the project's config (#tool-20261029-006); service new should call it for just that schema.

// @note #tool-20261203-004 todo : generateModel passes the schema path to anansi as a glob pattern
// @priority low
// @tags #tooling #codegen
// @author claude
// @see #tool-20261029-003
//
// cli.GenerateGo takes patterns, so a module or service name containing a glob metacharacter (* ? [ ] { })
// would be interpreted rather than matched literally. Names are not validated against those characters here.
// Fix: escape the path with doublestar.Escape, or add a path-based entry point upstream
// (cli.GenerateGoFiles(cfg, dryRun, paths...)) so no pattern is involved.

// generateModel generates the Go types for the schema at schemaPath with the
// project's anansi configuration, the same settings `hestia codegen golang`
// uses, so the two never disagree about package, naming or tags.
func generateModel(p *Project, schemaPath string) error {
	cfg, err := p.anansiConfig()
	if err != nil {
		return err
	}
	if err := cli.GenerateGo(cfg, false, filepath.ToSlash(schemaPath)); err != nil {
		return fmt.Errorf("generate model for %s: %w", schemaPath, err)
	}
	if !p.Cfg.moduleScoped() || !strings.HasSuffix(schemaPath, ".schema.json") {
		return nil
	}
	// anansi currently replaces only the final .json extension and writes
	// <entity>.schema.model.go; hestia's convention is <entity>.model.go.
	oldPath := strings.TrimSuffix(schemaPath, filepath.Ext(schemaPath)) + ".model.go"
	newPath := strings.TrimSuffix(schemaPath, ".schema.json") + ".model.go"
	if oldPath == newPath {
		return nil
	}
	if _, err := os.Stat(oldPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", oldPath, err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return fmt.Errorf("rename %s to %s: %w", oldPath, newPath, err)
	}
	fmt.Printf("Renamed %s -> %s\n", filepath.ToSlash(oldPath), filepath.ToSlash(newPath))
	return nil
}

func writeService(path, name, entity string, withModel bool, modelImport string) error {
	if withModel {
		content := fmt.Sprintf(`package %s

import (
	persistence "github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	%q
)

// %sService is the service for the %s domain. The model collection is
// initialized in the constructor by resolving persistence from the
// abstract.Container DI container; the struct is scaffolded once and then owned
// by the feature author.
type %sService struct {
	model *model.System%s
}

func New%sService(rt abstract.Container) (*%sService, error) {
	persist := abstract.MustResolve[persistence.Persistence](rt)
	logger := abstract.MustResolve[*zap.Logger](rt)

	m, err := model.InitSystem%sModel(persist, logger)
	if err != nil {
		return nil, err
	}
	return &%sService{model: m}, nil
}
`, name, modelImport, gen.Title(name), name, gen.Title(name), gen.Title(entity)+"s", gen.Title(name), gen.Title(name), gen.Title(entity)+"s", gen.Title(name))
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		return nil
	}

	content := fmt.Sprintf(`package %s

import (
	"github.com/asaidimu/hestia/core/abstract"
)

// %sService is the service for the %s domain. It has no persisted model; the
// struct is scaffolded once and then owned by the feature author.
type %sService struct{}

func New%sService(rt abstract.Container) (*%sService, error) {
	return &%sService{}, nil
}
`, name, gen.Title(name), name, gen.Title(name), gen.Title(name), gen.Title(name), gen.Title(name))
	return os.WriteFile(path, []byte(content), 0644)
}
