package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func resetInitFlags(t *testing.T) {
	t.Helper()
	initLibrary = false
	t.Cleanup(func() { initLibrary = false })
}

// newLibraryProject runs `hestia init <module-path> --library` in a fresh
// directory with a pre-seeded go.mod (replace → this repository, so tidy and
// build work offline against the module cache) and chdirs into it.
func newLibraryProject(t *testing.T, modPath string) string {
	t.Helper()
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(wd)))
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module "+modPath+"\n\ngo 1.27\n\nrequire github.com/asaidimu/hestia v0.0.0\n\nreplace github.com/asaidimu/hestia => "+repoRoot+"\n")
	if data, err := os.ReadFile(filepath.Join(repoRoot, "go.sum")); err == nil {
		writeTestFile(t, filepath.Join(dir, "go.sum"), string(data))
	}
	resetInitFlags(t)
	initLibrary = true
	if err := InitCmd.RunE(InitCmd, []string{modPath, dir}); err != nil {
		t.Fatalf("init --library: %v", err)
	}
	t.Chdir(dir)
	return dir
}

func TestInit_LibraryScaffold(t *testing.T) {
	dir := newLibraryProject(t, "example.com/mykit")

	cfg, err := readConfigStrict(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Module != "example.com/mykit" || cfg.CoreDir != "pkg" || cfg.Autogen != "internal/autogen" {
		t.Errorf("hestia.json = module %q core_dir %q autogen %q, want module example.com/mykit, core_dir pkg, autogen internal/autogen", cfg.Module, cfg.CoreDir, cfg.Autogen)
	}
	if len(cfg.Commands) != 0 {
		t.Errorf("library config must declare no commands, got %v", cfg.Commands)
	}

	for _, path := range []string{"pkg", "internal/autogen/modules.go", "Makefile", "AGENTS.md", ".agents/skills/hestia/SKILL.md", ".agents/skills/anansi/SKILL.md"} {
		if !exists(path) {
			t.Errorf("missing %s", path)
		}
	}
	for _, path := range []string{"cmd", ".env.example", ".gitignore"} {
		if exists(path) {
			t.Errorf("%s must not be written in library mode", path)
		}
	}

	if src := mustRead(t, "internal/autogen/modules.go"); !strings.Contains(src, "func Modules() []hestia.Module") {
		t.Errorf("library registry must use the project-wide Modules() function:\n%s", src)
	}
	mk := mustRead(t, "Makefile")
	for _, want := range []string{"sync:", "check:", "test:"} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile missing the %q target:\n%s", want, mk)
		}
	}
	if strings.Contains(mk, "run:") || strings.Contains(mk, "build:") {
		t.Errorf("library Makefile must not build or run an application:\n%s", mk)
	}
	if agents := mustRead(t, "AGENTS.md"); !strings.Contains(agents, "module library") || !strings.Contains(agents, "pkg/<module>") {
		t.Errorf("AGENTS.md is not the library orientation template:\n%s", agents)
	}
}

func TestInit_LibraryGrowFlow(t *testing.T) {
	dir := newLibraryProject(t, "example.com/mykit")

	if err := addModuleCmd.RunE(addModuleCmd, []string{"billing"}); err != nil {
		t.Fatalf("add module: %v", err)
	}
	for _, path := range []string{
		"pkg/billing/module.go",
		"pkg/billing/README.md",
		"pkg/billing/doc.go",
		"pkg/billing/services.go",
		"pkg/billing/migrations/registry.go",
	} {
		if !exists(path) {
			t.Errorf("missing %s", path)
		}
	}
	readme := mustRead(t, "pkg/billing/README.md")
	for _, want := range []string{
		`import billing "example.com/mykit/pkg/billing"`,
		"Modules: []hestia.Module{billing.New()}",
		"billing:<service>:<scope>:<action>",
		"hestia sync",
		"go test ./pkg/billing/...",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("module README missing %q:\n%s", want, readme)
		}
	}
	if doc := mustRead(t, "pkg/billing/doc.go"); !strings.Contains(doc, "// Package billing") {
		t.Errorf("doc.go missing the package doc:\n%s", doc)
	}

	if err := addServiceCmd.RunE(addServiceCmd, []string{"billing", "invoices"}); err != nil {
		t.Fatalf("add service: %v", err)
	}
	for _, path := range []string{
		"pkg/billing/invoices/service.go",
		"pkg/billing/invoices/handler.go",
		"pkg/billing/invoices/registrations.go",
		"pkg/billing/invoices/model/invoices.schema.json",
		"pkg/billing/invoices/model/invoices.model.go",
	} {
		if !exists(path) {
			t.Errorf("missing %s", path)
		}
	}
	if reg := mustRead(t, "internal/autogen/modules.go"); !strings.Contains(reg, "billing.New()") {
		t.Errorf("library registry does not include the module:\n%s", reg)
	}

	tidy := exec.Command("go", "mod", "tidy")
	tidy.Dir = dir
	if out, err := tidy.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, out)
	}
	build := exec.Command("go", "build", "./pkg/...")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./pkg/... failed for the library modules: %v\n%s", err, out)
	}
}

func TestInit_AppDefaultUnchanged(t *testing.T) {
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(wd)))
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/myapp\n\ngo 1.27\n\nrequire github.com/asaidimu/hestia v0.0.0\n\nreplace github.com/asaidimu/hestia => "+repoRoot+"\n")
	if data, err := os.ReadFile(filepath.Join(repoRoot, "go.sum")); err == nil {
		writeTestFile(t, filepath.Join(dir, "go.sum"), string(data))
	}
	resetInitFlags(t)
	initLibrary = false
	if err := InitCmd.RunE(InitCmd, []string{"example.com/myapp", dir}); err != nil {
		t.Fatalf("init: %v", err)
	}
	t.Chdir(dir)

	cfg, err := readConfigStrict(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CoreDir != "core" || cfg.ModulesDir != "modules" || len(cfg.Commands) != 1 {
		t.Errorf("app init config = %+v, want core/modules layout with one command", cfg)
	}
	for _, path := range []string{"cmd/myapp/main.go", ".env.example", "core", "modules", ".gitignore"} {
		if !exists(path) {
			t.Errorf("app init missing %s", path)
		}
	}
	if exists("pkg") {
		t.Error("app init must not create pkg/")
	}
	if agents := mustRead(t, "AGENTS.md"); strings.Contains(agents, "module library") {
		t.Error("app init wrote the library AGENTS.md")
	}
}
