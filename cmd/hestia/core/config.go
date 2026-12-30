package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// @note #tool-20261029-006 todo : Two config files describe overlapping layout and nothing checks they agree
// @priority low
// @tags #tooling #config
// @author claude
// @see #tool-20261029-001
// @see #tool-20261029-005
// @status resolved
// hestia.json is the source: anansiConfigFor derives the schema glob (core_dir and modules_dir), hestia's naming rule and anansi's defaults, and an anansi.json is applied on top with cli.LoadConfigOver, which sets only the fields the file contains. Verified that hestia's own repository, which has both files, derives and overlays to exactly what anansi.json alone gives. A malformed hestia.json is an error for the anansi-backed commands (see tool-20261203-002 for the rest).
//
// hestia.json (module, core_dir, modules_dir, autogen, commands) and anansi.json (schema.glob, lockfile, migrations_dir, tsgen.out, gogen, metadata) both encode where things live, for example whether the schema glob covers core_dir and modules_dir, and where migrations go (#tool-20261029-005).
// Options: keep both files but derive anansi defaults from hestia.json when keys are absent and report disagreement; or accept an "anansi" section in hestia.json while still honouring anansi.json for standalone use (precedence: explicit anansi.json, then the hestia.json section, then derived defaults). Avoid a third file or flag-only configuration. Depends on the embedding in #tool-20261029-001.

// Config is the project configuration read from hestia.json. Fields:
//
//   - module:      the Go module import path (e.g. github.com/user/app).
//   - core_dir:    directory holding default/shared modules, loaded by every
//     command. Defaults to "core".
//   - modules_dir: directory holding opt-in feature modules, selected per
//     command via uses. Defaults to "modules".
//   - autogen:     where generated code (the module registry) is written.
//     Defaults to "internal/autogen".
//   - commands:    named entry points. Each command declares the feature
//     modules it uses; core modules are always loaded implicitly.
//   - routes:      defaults for client route-table generation. Either a path
//     string or an object with an "out" field; out defaults to "routes.gen.ts".
//     `hestia generate routes --out` overrides it.
//   - sdk:         defaults for typed client SDK generation. Either a path
//     string or an object with an "out" field; out defaults to "sdk.gen.ts".
//     `hestia generate sdk --out` overrides it.
//   - modules:     LEGACY — directories where modules live. Accepts a single
//     string or a list. Honoured when core_dir/modules_dir are unset so old
//     projects keep working. New projects use core_dir + modules_dir.
//   - cmds:        LEGACY — names of entry points created via 'add cmd'.
type Config struct {
	Module     string                   `json:"module,omitempty"`
	CoreDir    string                   `json:"core_dir,omitempty"`
	ModulesDir string                   `json:"modules_dir,omitempty"`
	Autogen    string                   `json:"autogen,omitempty"`
	Commands   map[string]CommandConfig `json:"commands,omitempty"`
	Routes     *RouteConfig             `json:"routes,omitempty"`
	SDK        *SDKConfig               `json:"sdk,omitempty"`
	Modules    Modules                  `json:"modules,omitempty"`
	Cmds       []string                 `json:"cmds,omitempty"`
}

// RouteConfig configures client route-table generation. In hestia.json it may
// be written as "routes": "web/src/routes.gen.ts" or
// "routes": { "out": "web/src/routes.gen.ts" }.
type RouteConfig struct {
	Out string `json:"out,omitempty"`
}

func (r *RouteConfig) UnmarshalJSON(data []byte) error {
	var out string
	if err := json.Unmarshal(data, &out); err == nil {
		r.Out = out
		return nil
	}
	type routeConfig RouteConfig
	var cfg routeConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	*r = RouteConfig(cfg)
	return nil
}

// RoutesOutResolved returns the configured route-table output path or the
// default. Paths are relative to the project root unless absolute.
func (c Config) RoutesOutResolved() string {
	if c.Routes != nil && c.Routes.Out != "" {
		return c.Routes.Out
	}
	return "routes.gen.ts"
}

// SDKConfig configures typed client SDK generation. In hestia.json it may be
// written as "sdk": "web/src/sdk.gen.ts" or
// "sdk": { "out": "web/src/sdk.gen.ts" }.
type SDKConfig struct {
	Out string `json:"out,omitempty"`
}

func (s *SDKConfig) UnmarshalJSON(data []byte) error {
	var out string
	if err := json.Unmarshal(data, &out); err == nil {
		s.Out = out
		return nil
	}
	type sdkConfig SDKConfig
	var cfg sdkConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	*s = SDKConfig(cfg)
	return nil
}

// SDKOutResolved returns the configured SDK output path or the default. Paths
// are relative to the project root unless absolute.
func (c Config) SDKOutResolved() string {
	if c.SDK != nil && c.SDK.Out != "" {
		return c.SDK.Out
	}
	return "sdk.gen.ts"
}

// CommandConfig describes a single binary entry point: where its main.go
// lives and which opt-in feature modules it loads in addition to every core
// module.
type CommandConfig struct {
	Entry string   `json:"entry"`
	Uses  []string `json:"uses,omitempty"`
}

// CoreDirResolved returns the configured core directory or the default.
func (c Config) CoreDirResolved() string {
	if c.CoreDir != "" {
		return c.CoreDir
	}
	return "core"
}

// ModulesDirResolved returns the configured feature-module directory or the
// default. When only the legacy "modules" list is set, its first entry is
// used so old projects keep working.
func (c Config) ModulesDirResolved() string {
	if c.ModulesDir != "" {
		return c.ModulesDir
	}
	if len(c.Modules) > 0 {
		return c.Modules[0]
	}
	return "modules"
}

// AutogenResolved returns the configured autogen directory or the default.
func (c Config) AutogenResolved() string {
	if c.Autogen != "" {
		return c.Autogen
	}
	return "internal/autogen"
}

// UsesFor returns the feature modules a command declares.
func (c Config) UsesFor(cmd string) []string {
	if c.Commands == nil {
		return nil
	}
	return c.Commands[cmd].Uses
}

// moduleScoped reports whether the project uses the module-scoped layout:
// per-service models under <module>/<service>/model/ and per-module
// migrations under <module>/migrations/. New-style configs opt in by setting
// core_dir, modules_dir or commands; legacy configs (the "modules" list, or
// hestia's own repository) stay on the project-wide anansi path.
func (c Config) moduleScoped() bool {
	return c.CoreDir != "" || c.ModulesDir != "" || len(c.Commands) > 0
}

// effectiveModulesDirs returns the directories to scan for modules. New-style
// configs (core_dir/modules_dir/commands set) scan both core and modules
// dirs; legacy configs keep scanning the old "modules" list.
func effectiveModulesDirs(cfg Config) []string {
	if cfg.moduleScoped() {
		return []string{cfg.CoreDirResolved(), cfg.ModulesDirResolved()}
	}
	if len(cfg.Modules) > 0 {
		return []string(cfg.Modules)
	}
	return []string{"module"}
}

// Modules is a list of directories that hold modules. It unmarshals from
// either a single string or a JSON array; the first entry is the target used
// when scaffolding new modules/services.
type Modules []string

func (m *Modules) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*m = Modules{single}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*m = Modules(list)
	return nil
}

// @note #tool-20261203-002 todo : Most commands still read a malformed hestia.json as an empty one
// @priority low
// @tags #tooling #config
// @author claude
// @see #tool-20261029-006
//
// sync, migrate, codegen, schema and the model generation in `service new` use readConfigStrict and fail on a
// hestia.json they cannot parse. Every other command still goes through readConfig, which falls back to
// defaults without a word, so a typo there sends scaffolding to the legacy "module" directory instead of
// reporting the error. Make newProject strict once nothing relies on the fallback.

// readConfig returns the project's hestia.json, or an empty Config when the
// file is missing or malformed. Commands that must not guess (anything that
// derives paths from the config) use readConfigStrict instead.
func readConfig(root string) Config {
	cfg, _ := readConfigStrict(root)
	return cfg
}

// readConfigStrict is readConfig that reports a hestia.json it cannot read or
// parse instead of quietly falling back to defaults, which would send
// generated files to the wrong place. A missing file is not an error: it
// yields an empty Config, the same as for readConfig.
func readConfigStrict(root string) (Config, error) {
	path := filepath.Join(root, "hestia.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, nil
}

func writeConfig(root string, cfg Config) error {
	path := filepath.Join(root, "hestia.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	fmt.Printf("Wrote %s\n", path)
	return nil
}

func detectModulePath(root string) string {
	// Walk up from root looking for go.mod
	dir := root
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			// Read the first line: "module <path>"
			var line string
			for i := 0; i < len(data); i++ {
				if data[i] == '\n' {
					line = string(data[:i])
					break
				}
			}
			if len(line) > 7 && line[:7] == "module " {
				modPath := line[7:]
				// If root is a subdirectory of where go.mod is, append the relative path
				rel, err := filepath.Rel(dir, root)
				if err == nil && rel != "." {
					return modPath + "/" + filepath.ToSlash(rel)
				}
				return modPath
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
