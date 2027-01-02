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

var (
	// 'hestia add service'
	addServiceEntity  string
	addServiceNoModel bool

	// Deprecated 'hestia service new/generate' spellings.
	serviceNewEntity   string
	serviceNewModel    bool
	serviceGenerateAll bool
)

func init() {
	addServiceCmd.Flags().StringVar(&addServiceEntity, "entity", "", "Singular entity name override (default: derived from <service>)")
	addServiceCmd.Flags().BoolVar(&addServiceNoModel, "no-model", false, "Skip the persisted model package (schema + codegen) for a model-less service")
	AddCmd.AddCommand(addServiceCmd)

	GenerateCmd.AddCommand(generateServiceCmd)
	GenerateCmd.AddCommand(generateServicesCmd)

	// Deprecated spellings, kept through the transition (see
	// todo/active/cli-nomenclature.md): hidden groups whose subcommands
	// forward to their canonical replacements with a warning.
	serviceNewCmd.Flags().StringVar(&serviceNewEntity, "entity", "", "Singular entity name override (default: derived from <name>)")
	serviceNewCmd.Flags().BoolVar(&serviceNewModel, "model", true, "Generate a persisted model package (schema + codegen); disable for model-less services")
	ServiceCmd.AddCommand(serviceNewCmd)

	serviceGenerateCmd.Flags().BoolVar(&serviceGenerateAll, "all", false, "Regenerate every module's services and their collectors")
	ServiceCmd.AddCommand(serviceGenerateCmd)
}

// AddServiceCmd scaffolds a new service inside a module.
var addServiceCmd = &cobra.Command{
	Use:   "service <module> <service>",
	Short: "Add a new service inside a module",
	Long: `Scaffolds a service: a starter annotated ping handler (handler.go), the
service struct and constructor (service.go), and — unless --no-model — a
persisted model (schema + codegen) under model/. registrations.go and
policies.go are generated from the ping annotation so the service is wired
and buildable immediately.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAddService(args[0], args[1], addServiceEntity, !addServiceNoModel)
	},
}

// GenerateServiceCmd regenerates one service's derived wiring.
var generateServiceCmd = &cobra.Command{
	Use:   "service <module> <service>",
	Short: "Regenerate registrations.go and policies.go for a service",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenerateService(args[0], args[1])
	},
}

// GenerateServicesCmd regenerates every service's derived wiring.
var generateServicesCmd = &cobra.Command{
	Use:   "services",
	Short: "Regenerate every module's services and their collectors",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenerateServices()
	},
}

// @note #tool-20270102-002 todo status=open priority=medium tags=#tooling,#naming : drop the deprecated noun-first shims after the transition ages out
// @author z.ai
// @see #tool-20270102-001
//
// ServiceCmd and ModelCmd (service new / service generate / model new) forward to the
// canonical verb-first commands via warnDeprecated and are Hidden from help. Drop both
// groups once the old spellings have aged out of downstream docs and muscle memory; the
// removal is tracked as the follow-up in todo/active/cli-nomenclature.md.

// ServiceCmd holds the deprecated noun-first spellings. It is hidden so the
// canonical verb-first tree is what --help shows; its subcommands forward to
// their canonical replacements with a deprecation warning.
var ServiceCmd = &cobra.Command{
	Use:    "service",
	Short:  "Deprecated spellings for service scaffolding and generation",
	Hidden: true,
}

// serviceNewCmd is the deprecated 'hestia service new <module> <name>'.
var serviceNewCmd = &cobra.Command{
	Use:   "new <module> <name>",
	Short: "Add a new service inside a module (deprecated: use 'hestia add service')",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		warnDeprecated("hestia service new", "hestia add service <module> <service>")
		return runAddService(args[0], args[1], serviceNewEntity, serviceNewModel)
	},
}

// serviceGenerateCmd is the deprecated 'hestia service generate'.
var serviceGenerateCmd = &cobra.Command{
	Use:   "generate <module> <name>",
	Short: "Regenerate service code (deprecated: use 'hestia generate service')",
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
		if serviceGenerateAll {
			warnDeprecated("hestia service generate --all", "hestia generate services")
			return runGenerateServices()
		}
		warnDeprecated("hestia service generate", "hestia generate service <module> <service>")
		return runGenerateService(args[0], args[1])
	},
}

// runAddService scaffolds a service inside a module: handler.go with a
// starter annotated ping, service.go with the struct and constructor, and
// (withModel) the persisted model. It is the single service-creation path for
// 'hestia add service' and the deprecated 'hestia service new'.
func runAddService(module, service, entity string, withModel bool) error {
	p, err := newProject(".", false)
	if err != nil {
		return err
	}
	moduleDir, err := p.serviceModuleDir(module)
	if err != nil {
		return err
	}

	serviceDir := filepath.Join(moduleDir, service)
	if _, err := os.Stat(serviceDir); err == nil {
		return fmt.Errorf("service %q already exists at %s", service, serviceDir)
	}

	if entity == "" {
		entity = singularize(service)
	}

	if err := os.MkdirAll(serviceDir, 0755); err != nil {
		return fmt.Errorf("create %s: %w", serviceDir, err)
	}

	modelImport := p.moduleImport(serviceDir) + "/model"
	if withModel {
		modelDir := filepath.Join(serviceDir, "model")
		if _, err := p.createServiceModel(modelDir, service, entity); err != nil {
			return err
		}
	}

	servicePath := filepath.Join(serviceDir, "service.go")
	if err := writeService(servicePath, service, entity, withModel, modelImport); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(serviceDir, "handler.go"), scaffoldHandler(module, service)); err != nil {
		return err
	}

	if err := gen.Generate(serviceDir); err != nil {
		return fmt.Errorf("generate initial registrations for %s: %w", service, err)
	}
	fmt.Printf("Generated registrations.go and policies.go for %q\n", service)
	if seeded, err := gen.SeedSanitization(serviceDir); err != nil {
		return fmt.Errorf("seed sanitization.go for %s: %w", service, err)
	} else if seeded {
		fmt.Printf("Generated sanitization.go (seed) for %q\n", service)
	}

	fmt.Printf("Scaffolded service %q in module %q at %s\n", service, module, serviceDir)
	if err := p.refreshCollector(moduleDir); err != nil {
		return err
	}
	if withModel {
		fmt.Println("Next: run `hestia sync` to generate its migration and keep the project in step.")
	}
	return nil
}

// runGenerateService regenerates one service's registrations.go,
// policies.go and sanitization seed, then the module's collectors. It is the
// single path for 'hestia generate service' and the deprecated
// 'hestia service generate'.
func runGenerateService(module, service string) error {
	p, err := newProject(".", false)
	if err != nil {
		return err
	}
	moduleDir, err := p.serviceModuleDir(module)
	if err != nil {
		return err
	}
	dir := filepath.Join(moduleDir, service)
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("service %q not found at %s", service, dir)
	}
	if err := gen.Generate(dir); err != nil {
		return fmt.Errorf("generate %s: %w", service, err)
	}
	fmt.Printf("Generated registrations.go and policies.go for %q\n", service)
	if seeded, err := gen.SeedSanitization(dir); err != nil {
		return fmt.Errorf("seed sanitization.go for %s: %w", service, err)
	} else if seeded {
		fmt.Printf("Generated sanitization.go (seed) for %q\n", service)
	}

	return p.refreshCollector(moduleDir)
}

// runGenerateServices regenerates every service in every module. It is
// 'hestia generate services' (and the deprecated 'service generate --all'),
// shared with 'hestia sync'.
func runGenerateServices() error {
	p, err := newProject(".", false)
	if err != nil {
		return err
	}
	if err := p.regenerateAllServices(); err != nil {
		if errors.Is(err, errNoModules) {
			fmt.Println("no modules found, nothing to generate")
			return nil
		}
		return err
	}
	return nil
}

// errNoModules is returned when a project has no modules to regenerate.
var errNoModules = errors.New("no modules found")

// regenerateAllServices regenerates registrations.go, policies.go and the
// sanitization seed for every service in every module, then each module's
// collectors. It is `generate services`, shared with `hestia sync`.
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

// scaffoldHandler renders the starter handler.go for a service: an annotated
// ping whose @hestia.register block is the onboarding example for the wire
// grammar, plus its input/result types.
func scaffoldHandler(module, service string) string {
	t := gen.Title(service)
	return fmt.Sprintf(`package %s

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/hestia/core/abstract"
)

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
`,
		service,
		module, service,
		t, t, t, t,
		t, t, t, t,
	)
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
