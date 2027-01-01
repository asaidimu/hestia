package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/asaidimu/go-anansi/v8/cli"
	"github.com/asaidimu/go-anansi/v8/codegen/golang"
	"github.com/spf13/cobra"
)

// anansiConfigFile is the optional file that overrides the settings hestia
// derives for anansi. Projects that do not need to change anything have none.
const anansiConfigFile = "anansi.json"

// @note #tool-20261203-003 todo : hestia agents installs only anansi's skill, not hestia's
// @priority low
// @tags #tooling #agents
// @author claude
// @see #tool-20261029-001
// @status resolved
// Resolved: hestia's skill is now exposed through an exported embed in the
// repository-root skills package (skills/embed.go), and the mounted `agents`
// command is wrapped to install both skills (anansi's then hestia's, plus the
// project AGENTS.md for local installs in hestia projects). `hestia init`
// installs the same set into new projects.
//
// The mounted `agents` command installs anansi's bundled skill, so `hestia agents` does not install hestia's
// own skill (skills/SKILL.md). go:embed cannot reach ../../skills from cmd/hestia/core: the file would have to
// move under cmd/hestia (leaving the repository-root copy as a link or generated), or be exposed through an
// exported embed in a package at the repository root. Until then hestia's skill is installed by hand.

// AnansiCmds returns anansi's code generation and agent commands so they run
// as `hestia codegen` and `hestia agents`, from the anansi version this binary
// was built with and the project's own configuration, with no second tool to
// install.
//
// anansi's scaffold command is left out: `hestia init` and `hestia add` own
// project and module creation, and `add` already carries a "scaffold" alias.
// anansi's schema and migrate commands are replaced by hestia's own `model new`
// and `migrate`, which understand module-scoped model and migration directories.
func AnansiCmds() []*cobra.Command {
	var cmds []*cobra.Command
	for _, c := range cli.Commands(cli.Options{Config: resolveAnansiConfig}) {
		switch c.Name() {
		case "scaffold":
			// hestia init and add own project/module creation.
			continue
		case "schema", "migrate":
			// Replaced by hestia's own `model new` and `migrate` commands,
			// which understand module-scoped model and migration directories.
			continue
		case "codegen":
			wrapCodegenGolangModelNames(c)
			cmds = append(cmds, c)
		case "agents":
			// Extend anansi's installer with hestia's own skill and the
			// project AGENTS.md (see wrapAgentsCmd).
			wrapAgentsCmd(c)
			cmds = append(cmds, c)
		default:
			cmds = append(cmds, c)
		}
	}
	return cmds
}

// wrapCodegenGolangModelNames keeps new-style projects on the
// <entity>.schema.json -> <entity>.model.go naming convention. anansi's
// generator currently writes <entity>.schema.model.go (it replaces only the
// final .json extension), so after a successful non-dry-run generation any
// such output is renamed.
func wrapCodegenGolangModelNames(codegen *cobra.Command) {
	for _, sub := range codegen.Commands() {
		if sub.Name() != "golang" || sub.RunE == nil {
			continue
		}
		orig := sub.RunE
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			if err := orig(cmd, args); err != nil {
				return err
			}
			if dry, _ := cmd.Flags().GetBool("dry-run"); dry {
				return nil
			}
			p, err := newProject(".", false)
			if err != nil || !p.Cfg.moduleScoped() {
				return nil
			}
			return p.renameGeneratedModels()
		}
	}
}

// hestiaNameRules is hestia's naming convention for service models: a schema
// named _order_ becomes the type SystemOrder, which the generated service
// template refers to as model.SystemOrder. Every hestia service follows it, so
// it belongs in the derived configuration rather than in anyone's anansi.json.
func hestiaNameRules() []golang.NameRule {
	return []golang.NameRule{golang.MustCompileRule("^_(.+)_$", "System")}
}

// schemaGlob returns the glob that matches the schemas under dirs, using brace
// alternation when there is more than one directory.
func schemaGlob(dirs []string) string {
	return globUnderDirs(dirs, "/**/*.schema.json", "**/*.schema.json")
}

// modelGlob returns the glob for service models in the module-scoped layout:
// <core_dir|modules_dir>/<module>/<service>/model/**/*.schema.json.
func modelGlob(dirs []string) string {
	return globUnderDirs(dirs, "/*/*/model/**/*.schema.json", "*/*/model/**/*.schema.json")
}

func globUnderDirs(dirs []string, suffix, rootSuffix string) string {
	seen := make(map[string]bool, len(dirs))
	var clean []string
	for _, d := range dirs {
		d = filepath.ToSlash(filepath.Clean(d))
		if d == "." {
			return rootSuffix
		}
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		clean = append(clean, d)
	}

	switch len(clean) {
	case 0:
		return ""
	case 1:
		return clean[0] + suffix
	default:
		return "{" + strings.Join(clean, ",") + "}" + suffix
	}
}

// anansiConfigFor derives the anansi settings for a hestia project from its
// hestia.json. Legacy projects keep a project-wide schema glob and migration
// layout (overlayable through anansi.json). Module-scoped projects scan only
// service model directories for codegen; migration paths are derived per
// module by moduleAnansiConfig.
func anansiConfigFor(cfg Config) *cli.Config {
	c := cli.DefaultConfig()
	if cfg.moduleScoped() {
		if glob := modelGlob(effectiveModulesDirs(cfg)); glob != "" {
			c.Schema.Glob = glob
		}
	} else if glob := schemaGlob(effectiveModulesDirs(cfg)); glob != "" {
		c.Schema.Glob = glob
	}
	c.GoGen.NameRules = hestiaNameRules()
	return c
}

// anansiConfigAt returns the anansi configuration for the project at root: the
// settings derived from its hestia.json, with any field set in the project's
// anansi.json applied on top. A malformed hestia.json is an error rather than a
// silent fall back to defaults, because the schema glob and so every generated
// file would follow it.
func anansiConfigAt(root string) (*cli.Config, error) {
	cfg, err := readConfigStrict(root)
	if err != nil {
		return nil, err
	}
	configPath := filepath.Join(root, anansiConfigFile)
	if cfg.moduleScoped() {
		if err := rejectModuleScopedSchemaOverrides(configPath); err != nil {
			return nil, err
		}
	}
	return cli.LoadConfigOver(anansiConfigFor(cfg), configPath)
}

// rejectModuleScopedSchemaOverrides refuses root anansi.json overrides of the
// schema glob, lockfile or migrations directory in module-scoped projects.
// Those paths are derived per module from hestia.json so a project-wide
// override would silently move every module back to one shared migration
// location and break per-command module isolation.
func rejectModuleScopedSchemaOverrides(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s: %w", path, err)
	}
	var file struct {
		Schema struct {
			Glob          string `json:"glob"`
			Lockfile      string `json:"lockfile"`
			MigrationsDir string `json:"migrations_dir"`
		} `json:"schema"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	for field, value := range map[string]string{
		"glob":           file.Schema.Glob,
		"lockfile":       file.Schema.Lockfile,
		"migrations_dir": file.Schema.MigrationsDir,
	} {
		if value != "" {
			return fmt.Errorf("%s sets schema.%s: module-scoped projects derive per-module schema paths from hestia.json and cannot override them", anansiConfigFile, field)
		}
	}
	return nil
}

// moduleAnansiConfig returns the anansi configuration for one module: the
// project's generator options and metadata settings, with the schema glob,
// lockfile and migrations directory pinned to the module's own model and
// migrations directories. Paths are absolute because go-anansi resolves
// config paths against the process working directory.
func (p *Project) moduleAnansiConfig(moduleDir string) (*cli.Config, error) {
	cfg, err := p.anansiConfig()
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(moduleDir) {
		moduleDir = filepath.Join(p.Root, moduleDir)
	}
	absDir, err := filepath.Abs(moduleDir)
	if err != nil {
		return nil, fmt.Errorf("resolve module directory %s: %w", moduleDir, err)
	}
	absDir = filepath.ToSlash(filepath.Clean(absDir))
	cfg.Schema.Glob = filepath.ToSlash(filepath.Join(absDir, "**", "model", "**", "*.schema.json"))
	cfg.Schema.Lockfile = filepath.ToSlash(filepath.Join(absDir, "migrations", "schemas.lock.json"))
	cfg.Schema.MigrationsDir = filepath.ToSlash(filepath.Join(absDir, "migrations"))
	return cfg, nil
}

// anansiConfig is anansiConfigAt for the project p.
func (p *Project) anansiConfig() (*cli.Config, error) {
	return anansiConfigAt(p.Root)
}

// resolveAnansiConfig supplies the configuration to the mounted anansi
// commands. Like every hestia command it works from the current directory,
// which must be a hestia project (hestia.json) or a plain anansi project
// (anansi.json).
func resolveAnansiConfig() (*cli.Config, error) {
	const root = "."

	_, hestiaErr := os.Stat(filepath.Join(root, "hestia.json"))
	_, anansiErr := os.Stat(filepath.Join(root, anansiConfigFile))

	switch {
	case hestiaErr != nil && anansiErr != nil:
		dir, _ := filepath.Abs(root)
		return nil, fmt.Errorf("no hestia.json or %s in %s: run this from the project root, or `hestia init` to create a project", anansiConfigFile, dir)
	case hestiaErr != nil:
		// An anansi project that is not a hestia one: use it as anansi would.
		return cli.LoadConfig(filepath.Join(root, anansiConfigFile))
	default:
		return anansiConfigAt(root)
	}
}
