package core

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newSyncProject creates a project with one module "shop" and one service
// "orders", and makes it the working directory, as every hestia command expects.
func newSyncProject(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/proj\n\ngo 1.27\n")
	writeTestFile(t, filepath.Join(dir, "hestia.json"), `{"module":"example.com/proj","core_dir":"core","modules_dir":"modules"}`)
	for _, d := range []string{"core", "modules"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)

	if err := scaffoldModuleCmd.RunE(scaffoldModuleCmd, []string{"shop"}); err != nil {
		t.Fatalf("add module: %v", err)
	}
	if err := serviceNewCmd.RunE(serviceNewCmd, []string{"shop", "orders"}); err != nil {
		t.Fatalf("service new: %v", err)
	}
}

func runSync(t *testing.T, check, dryRun bool) error {
	t.Helper()
	syncCheck, syncDryRun = check, dryRun
	t.Cleanup(func() { syncCheck, syncDryRun = false, false })
	return SyncCmd.RunE(SyncCmd, nil)
}

// snapshot returns every file under the working directory with its contents,
// so a test can assert that a command wrote nothing at all.
func snapshot(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func assertUnchanged(t *testing.T, before map[string]string) {
	t.Helper()
	after := snapshot(t)
	for path, content := range after {
		old, ok := before[path]
		switch {
		case !ok:
			t.Errorf("created %s", path)
		case old != content:
			t.Errorf("modified %s", path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			t.Errorf("deleted %s", path)
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

const ordersSchema = "core/shop/orders/model/orders.schema.json"
const ordersModel = "core/shop/orders/model/orders.model.go"

func TestServiceNew_ModelIsGeneratedAndRecognisedAsGenerated(t *testing.T) {
	newSyncProject(t)

	file, err := parser.ParseFile(token.NewFileSet(), ordersModel, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	// gopls and linters decide this from where the "Code generated" comment sits.
	if !ast.IsGenerated(file) {
		t.Error("the generated-code header must come before the package clause")
	}
	if file.Name.Name != "model" {
		t.Errorf("package = %q, want model", file.Name.Name)
	}
	src, _ := os.ReadFile(ordersModel)
	if !strings.Contains(string(src), "type SystemOrder struct") {
		t.Error("the service template refers to model.SystemOrder, so the naming convention must produce it")
	}
}

func TestServiceNew_NoPerServiceMigrationsDirectory(t *testing.T) {
	newSyncProject(t)

	// Migrations belong to the module, never to a service's model directory.
	for _, dir := range []string{
		"core/shop/orders/model/migrations",
		"core/shop/shop/model/migrations",
	} {
		if exists(dir) {
			t.Errorf("%s was scaffolded but nothing uses it", dir)
		}
	}
	if !exists("core/shop/migrations/registry.go") {
		t.Error("add module should scaffold the module migrations package")
	}
	modSrc := mustRead(t, "core/shop/module.go")
	if !strings.Contains(modSrc, "Migrate(ctx context.Context, p base.Persistence) error") {
		t.Errorf("module.go does not implement Migrate:\n%s", modSrc)
	}
}

func TestServiceNew_HonoursAnansiJSON(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/proj\n\ngo 1.27\n")
	writeTestFile(t, filepath.Join(dir, "hestia.json"), `{"module":"example.com/proj","core_dir":"core","modules_dir":"modules"}`)
	writeTestFile(t, filepath.Join(dir, "anansi.json"), `{"gogen":{"name_rules":[{"pattern":"^_(.+)_$","prefix":"Acme"}]}}`)
	for _, d := range []string{"core", "modules"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	if err := scaffoldModuleCmd.RunE(scaffoldModuleCmd, []string{"shop"}); err != nil {
		t.Fatal(err)
	}
	if err := serviceNewCmd.RunE(serviceNewCmd, []string{"shop", "orders"}); err != nil {
		t.Fatal(err)
	}

	src, err := os.ReadFile(ordersModel)
	if err != nil {
		t.Fatal(err)
	}
	// Proof that `service new` and `hestia codegen golang` read the same settings.
	if !strings.Contains(string(src), "type AcmeOrder struct") {
		t.Error("the project's name_rules were ignored by service new")
	}
}

func TestSync_EndToEnd(t *testing.T) {
	newSyncProject(t)

	t.Run("check fails on a project with no migration and writes nothing", func(t *testing.T) {
		before := snapshot(t)
		err := runSync(t, true, false)
		if err == nil || !strings.Contains(err.Error(), "migrations needed") {
			t.Fatalf("err = %v, want a migrations-needed failure", err)
		}
		assertUnchanged(t, before)
	})

	t.Run("dry run writes nothing", func(t *testing.T) {
		before := snapshot(t)
		if err := runSync(t, false, true); err != nil {
			t.Fatal(err)
		}
		assertUnchanged(t, before)
	})

	t.Run("check and dry run cannot be combined", func(t *testing.T) {
		err := runSync(t, true, true)
		if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("sync runs every step", func(t *testing.T) {
		if err := runSync(t, false, false); err != nil {
			t.Fatal(err)
		}
		// One migrations package and lockfile owned by the module.
		if !exists("core/shop/migrations/registry.go") || !exists("core/shop/migrations/schemas.lock.json") {
			t.Error("migrations were not generated inside the module")
		}
		if exists("migrations") || exists("schemas.lock.json") {
			t.Error("migrations were generated at the project level")
		}
		if exists("core/shop/orders/model/migrations") {
			t.Error("a per-service migrations directory appeared")
		}
		reg, err := os.ReadFile("internal/autogen/modules.go")
		if err != nil || !strings.Contains(string(reg), "shop") {
			t.Errorf("module registry was not regenerated: %v", err)
		}
		if !exists("core/shop/orders/registrations.go") {
			t.Error("service wiring was not regenerated")
		}
	})

	t.Run("check passes once up to date", func(t *testing.T) {
		if err := runSync(t, true, false); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a schema change is detected, then fixed by sync", func(t *testing.T) {
		raw, err := os.ReadFile(ordersSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		schema["fields"].(map[string]any)["01a24000-e0a0-7398-9d61-f3eb8dd85490"] = map[string]any{
			"name": "price", "type": "number",
		}
		raw, _ = json.MarshalIndent(schema, "", "  ")
		writeTestFile(t, ordersSchema, string(raw))

		if err := runSync(t, true, false); err == nil || !strings.Contains(err.Error(), "migrations needed") {
			t.Fatalf("err = %v, want drift to be reported", err)
		}
		if err := runSync(t, false, false); err != nil {
			t.Fatal(err)
		}
		if err := runSync(t, true, false); err != nil {
			t.Fatalf("still out of date after sync: %v", err)
		}
		src, _ := os.ReadFile(ordersModel)
		if !strings.Contains(string(src), "Price") {
			t.Error("the model was not regenerated with the new field")
		}
	})
}

func TestSync_FreshProjectWithNoSchemasOrModules(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/fresh\n\ngo 1.27\n")
	writeTestFile(t, filepath.Join(dir, "hestia.json"), `{"module":"example.com/fresh","core_dir":"core","modules_dir":"modules"}`)
	for _, d := range []string{"core", "modules"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)

	// The state right after `hestia init`: nothing to migrate or wire is not a failure.
	for _, mode := range []struct {
		name          string
		check, dryRun bool
	}{{"sync", false, false}, {"check", true, false}, {"dry run", false, true}} {
		if err := runSync(t, mode.check, mode.dryRun); err != nil {
			t.Errorf("%s: %v", mode.name, err)
		}
	}
	if exists("migrations") {
		t.Error("nothing to migrate, but a migrations directory appeared")
	}
}

func TestSync_MalformedHestiaJSONIsAnError(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "hestia.json"), `{ "module": `)
	t.Chdir(dir)

	err := runSync(t, false, false)
	if err == nil || !strings.Contains(err.Error(), "hestia.json") {
		t.Fatalf("err = %v, want an error naming hestia.json", err)
	}
}
