package core

import (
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
//
// The mounted `agents` command installs anansi's bundled skill, so `hestia agents` does not install hestia's
// own skill (skills/SKILL.md). go:embed cannot reach ../../skills from cmd/hestia/core: the file would have to
// move under cmd/hestia (leaving the repository-root copy as a link or generated), or be exposed through an
// exported embed in a package at the repository root. Until then hestia's skill is installed by hand.

// AnansiCmds returns anansi's schema, migration, code generation and agent
// commands so they run as `hestia schema`, `hestia migrate`, `hestia codegen`
// and `hestia agents`, from the anansi version this binary was built with and
// the project's own configuration, with no second tool to install.
//
// anansi's scaffold command is left out: `hestia init` and `hestia add` own
// project and module creation, and `add` already carries a "scaffold" alias.
func AnansiCmds() []*cobra.Command {
	var cmds []*cobra.Command
	for _, c := range cli.Commands(cli.Options{Config: resolveAnansiConfig}) {
		if c.Name() == "scaffold" {
			continue
		}
		cmds = append(cmds, c)
	}
	return cmds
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
	const suffix = "/**/*.schema.json"

	seen := make(map[string]bool, len(dirs))
	var clean []string
	for _, d := range dirs {
		d = filepath.ToSlash(filepath.Clean(d))
		if d == "." {
			return "**/*.schema.json"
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
// hestia.json: schemas are found under the core and module directories, and
// generated types follow hestia's naming convention. Everything else keeps
// anansi's defaults: schemas.lock.json at the project root and migrations in
// migrations/, one project-level package that the app applies through its
// Migrate hook.
func anansiConfigFor(cfg Config) *cli.Config {
	c := cli.DefaultConfig()
	if glob := schemaGlob(effectiveModulesDirs(cfg)); glob != "" {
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
	return cli.LoadConfigOver(anansiConfigFor(cfg), filepath.Join(root, anansiConfigFile))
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
