package core

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/asaidimu/go-anansi/v8/cli"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaGlob(t *testing.T) {
	cases := []struct {
		name string
		dirs []string
		want string
	}{
		{"core and modules", []string{"core", "modules"}, "{core,modules}/**/*.schema.json"},
		{"single directory", []string{"core/system"}, "core/system/**/*.schema.json"},
		{"legacy default", []string{"module"}, "module/**/*.schema.json"},
		{"duplicates and spelling variants collapse", []string{"a", "a", "./a", "a/"}, "a/**/*.schema.json"},
		{"trailing separators are cleaned", []string{"core/", "modules/"}, "{core,modules}/**/*.schema.json"},
		{"the project root matches everything", []string{"."}, "**/*.schema.json"},
		{"no directories leaves the default alone", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := schemaGlob(tc.dirs); got != tc.want {
				t.Fatalf("schemaGlob(%v) = %q, want %q", tc.dirs, got, tc.want)
			}
		})
	}
}

func TestAnansiConfigFor(t *testing.T) {
	def := cli.DefaultConfig()

	cases := []struct {
		name string
		cfg  Config
		glob string
	}{
		{"new style scans service models", Config{CoreDir: "core", ModulesDir: "modules"}, "{core,modules}/*/*/model/**/*.schema.json"},
		{"legacy modules list", Config{Modules: Modules{"core/system"}}, "core/system/**/*.schema.json"},
		{"no configuration falls back to the legacy directory", Config{}, "module/**/*.schema.json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := anansiConfigFor(tc.cfg)
			if got.Schema.Glob != tc.glob {
				t.Errorf("glob = %q, want %q", got.Schema.Glob, tc.glob)
			}
			// One project-level migrations package and lockfile: anansi's defaults.
			if got.Schema.Lockfile != def.Schema.Lockfile || got.Schema.MigrationsDir != def.Schema.MigrationsDir {
				t.Errorf("lockfile/migrations = %q/%q, want the anansi defaults %q/%q",
					got.Schema.Lockfile, got.Schema.MigrationsDir, def.Schema.Lockfile, def.Schema.MigrationsDir)
			}
		})
	}
}

// A schema named _order_ must become SystemOrder: the generated service
// template refers to model.SystemOrder.
func TestAnansiConfigFor_NamingConvention(t *testing.T) {
	rules := anansiConfigFor(Config{}).GoGen.NameRules
	if len(rules) != 1 {
		t.Fatalf("want exactly the hestia naming rule, got %d rules", len(rules))
	}
	if rules[0].Prefix != "System" || !rules[0].Pattern.MatchString("_order_") || rules[0].Pattern.MatchString("order") {
		t.Fatalf("rule = %q -> %q does not implement _<entity>_ -> System<Entity>", rules[0].Pattern, rules[0].Prefix)
	}
}

func TestAnansiConfigAt_Overlay(t *testing.T) {
	newProject := func(t *testing.T, anansiJSON string) string {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "hestia.json"), `{"module":"example.com/p","core_dir":"core","modules_dir":"modules"}`)
		if anansiJSON != "" {
			writeTestFile(t, filepath.Join(root, "anansi.json"), anansiJSON)
		}
		return root
	}

	t.Run("without anansi.json the derived settings stand", func(t *testing.T) {
		cfg, err := anansiConfigAt(newProject(t, ""))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Schema.Glob != "{core,modules}/*/*/model/**/*.schema.json" {
			t.Fatalf("glob = %q", cfg.Schema.Glob)
		}
	})

	t.Run("a partial anansi.json does not reset the derived glob", func(t *testing.T) {
		cfg, err := anansiConfigAt(newProject(t, `{"metadata":{"schema_path":"meta.schema.json"}}`))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Metadata.SchemaPath != "meta.schema.json" {
			t.Errorf("metadata.schema_path = %q, want the file's value", cfg.Metadata.SchemaPath)
		}
		if cfg.Schema.Glob != "{core,modules}/*/*/model/**/*.schema.json" {
			t.Errorf("glob = %q: a file that does not mention it must leave the derived value alone", cfg.Schema.Glob)
		}
		if len(cfg.GoGen.NameRules) != 1 {
			t.Errorf("the naming convention was lost: %d rules", len(cfg.GoGen.NameRules))
		}
	})

	t.Run("schema path overrides are rejected in module-scoped projects", func(t *testing.T) {
		for _, field := range []string{
			`{"schema":{"glob":"only/here/**/*.schema.json"}}`,
			`{"schema":{"lockfile":"x.lock.json"}}`,
			`{"schema":{"migrations_dir":"db/migrations/"}}`,
		} {
			_, err := anansiConfigAt(newProject(t, field))
			if err == nil || !strings.Contains(err.Error(), "module-scoped") {
				t.Errorf("%s: err = %v, want a module-scoped override rejection", field, err)
			}
		}
	})

	t.Run("a malformed anansi.json is an error", func(t *testing.T) {
		if _, err := anansiConfigAt(newProject(t, `{not json`)); err == nil {
			t.Fatal("want an error")
		}
	})
}

func TestAnansiConfigAt_LegacySchemaOverridesStillWork(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "hestia.json"), `{"module":"example.com/p","modules":["core/system"]}`)
	writeTestFile(t, filepath.Join(root, "anansi.json"), `{"schema":{"glob":"only/here/**/*.schema.json","lockfile":"x.lock.json","migrations_dir":"db/migrations"}}`)
	cfg, err := anansiConfigAt(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Schema.Glob != "only/here/**/*.schema.json" || cfg.Schema.Lockfile != "x.lock.json" || cfg.Schema.MigrationsDir != "db/migrations" {
		t.Fatalf("schema settings = %+v, want legacy anansi.json overrides", cfg.Schema)
	}
}

func TestModuleAnansiConfig(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "hestia.json"), `{"module":"example.com/p","core_dir":"core","modules_dir":"modules"}`)
	writeTestFile(t, filepath.Join(dir, "anansi.json"), `{"gogen":{"name_rules":[{"pattern":"^_(.+)_$","prefix":"Acme"}]}}`)
	t.Chdir(dir)
	p, err := newProject(".", false)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := p.moduleAnansiConfig("core/shop")
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs("core/shop")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.ToSlash(abs)
	if cfg.Schema.Glob != want+"/**/model/**/*.schema.json" {
		t.Errorf("glob = %q, want %q", cfg.Schema.Glob, want+"/**/model/**/*.schema.json")
	}
	if cfg.Schema.Lockfile != want+"/migrations/schemas.lock.json" {
		t.Errorf("lockfile = %q", cfg.Schema.Lockfile)
	}
	if cfg.Schema.MigrationsDir != want+"/migrations" {
		t.Errorf("migrations_dir = %q", cfg.Schema.MigrationsDir)
	}
	if len(cfg.GoGen.NameRules) != 1 || cfg.GoGen.NameRules[0].Prefix != "Acme" {
		t.Errorf("generator options were not inherited: %+v", cfg.GoGen.NameRules)
	}
}

func TestAnansiConfigAt_MalformedHestiaJSON(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "hestia.json"), `{ "module": `)
	_, err := anansiConfigAt(root)
	if err == nil || !strings.Contains(err.Error(), "hestia.json") {
		t.Fatalf("err = %v, want an error naming hestia.json (not a silent fall back to defaults)", err)
	}
}

func TestReadConfig_StaysLenient(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "hestia.json"), `{ "module": `)
	if got := readConfig(root); !reflect.DeepEqual(got, Config{}) {
		t.Fatalf("readConfig must keep falling back to an empty Config for the other commands, got %+v", got)
	}
}

func TestResolveAnansiConfig(t *testing.T) {
	t.Run("outside any project", func(t *testing.T) {
		t.Chdir(t.TempDir())
		_, err := resolveAnansiConfig()
		if err == nil || !strings.Contains(err.Error(), "hestia.json") || !strings.Contains(err.Error(), "anansi.json") {
			t.Fatalf("err = %v, want a message naming both files", err)
		}
	})

	t.Run("a hestia project", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "hestia.json"), `{"core_dir":"core","modules_dir":"modules"}`)
		t.Chdir(dir)
		cfg, err := resolveAnansiConfig()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Schema.Glob != "{core,modules}/*/*/model/**/*.schema.json" {
			t.Fatalf("glob = %q", cfg.Schema.Glob)
		}
	})

	t.Run("a plain anansi project is used as anansi would", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "anansi.json"), `{"schema":{"glob":"schemas/**/*.schema.json"}}`)
		t.Chdir(dir)
		cfg, err := resolveAnansiConfig()
		if err != nil {
			t.Fatal(err)
		}
		if len(cfg.GoGen.NameRules) != 0 {
			t.Fatalf("hestia's naming convention must not leak into a non-hestia project: %d rules", len(cfg.GoGen.NameRules))
		}
	})
}

func TestAnansiCmds_Surface(t *testing.T) {
	var names []string
	for _, c := range AnansiCmds() {
		if c.HasParent() {
			t.Errorf("%s must be unparented so main can attach it", c.Name())
		}
		names = append(names, c.Name())
	}
	sort.Strings(names)

	want := []string{"agents", "codegen"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("mounted commands = %v, want %v (scaffold is left out: init and add own project creation; hestia owns migrate/model)", names, want)
	}
}

// Hestia's own repository has both a hestia.json and an anansi.json. Deriving
// from the first and overlaying the second must reproduce exactly what anansi
// reads from the second alone, or the library's own workflow would change.
func TestAnansiConfigAt_OwnRepositoryIsUnchanged(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	for _, f := range []string{"hestia.json", "anansi.json"} {
		if _, err := os.Stat(filepath.Join(root, f)); err != nil {
			t.Skipf("not running from the hestia repository: %v", err)
		}
	}

	got, err := anansiConfigAt(root)
	if err != nil {
		t.Fatal(err)
	}
	want, err := cli.LoadConfig(filepath.Join(root, "anansi.json"))
	if err != nil {
		t.Fatal(err)
	}

	if got.Schema != want.Schema {
		t.Errorf("schema settings differ:\n got  %+v\n want %+v", got.Schema, want.Schema)
	}
	if got.TSGen != want.TSGen {
		t.Errorf("typescript settings differ:\n got  %+v\n want %+v", got.TSGen, want.TSGen)
	}
	if got.GoGen.Mode != want.GoGen.Mode || got.GoGen.ScopedPackages != want.GoGen.ScopedPackages {
		t.Errorf("go generation settings differ: got mode=%v scoped=%v, want mode=%v scoped=%v",
			got.GoGen.Mode, got.GoGen.ScopedPackages, want.GoGen.Mode, want.GoGen.ScopedPackages)
	}
	if len(got.GoGen.NameRules) != len(want.GoGen.NameRules) {
		t.Fatalf("%d name rules, want %d", len(got.GoGen.NameRules), len(want.GoGen.NameRules))
	}
	for i := range want.GoGen.NameRules {
		g, w := got.GoGen.NameRules[i], want.GoGen.NameRules[i]
		if g.Pattern.String() != w.Pattern.String() || g.Prefix != w.Prefix {
			t.Errorf("name rule %d = %q->%q, want %q->%q", i, g.Pattern, g.Prefix, w.Pattern, w.Prefix)
		}
	}
}
