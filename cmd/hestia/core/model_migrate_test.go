package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetModelFlags(t *testing.T) {
	t.Helper()
	modelNewModule, modelNewService, modelNewEntity = "", "", ""
	t.Cleanup(func() {
		modelNewModule, modelNewService, modelNewEntity = "", "", ""
	})
}

func resetMigrateFlags(t *testing.T) {
	t.Helper()
	migrateCheck, migrateDryRun = false, false
	migrateSquashModule, migrateSquashDryRun = "", false
	t.Cleanup(func() {
		migrateCheck, migrateDryRun = false, false
		migrateSquashModule, migrateSquashDryRun = "", false
	})
}

func TestModelNew_InfersSingleService(t *testing.T) {
	newCLIProject(t, `{"module":"example.com/app","core_dir":"core","modules_dir":"modules"}`)
	resetModelFlags(t)
	if err := scaffoldModuleCmd.RunE(scaffoldModuleCmd, []string{"shop"}); err != nil {
		t.Fatalf("add module: %v", err)
	}

	modelNewModule = "shop"
	if err := modelNewCmd.RunE(modelNewCmd, []string{"customers"}); err != nil {
		t.Fatalf("model new: %v", err)
	}
	schemaPath := "core/shop/shop/model/customers.schema.json"
	modelPath := "core/shop/shop/model/customers.model.go"
	if !exists(schemaPath) || !exists(modelPath) {
		t.Fatalf("model new did not create %s and %s", schemaPath, modelPath)
	}
	if !strings.Contains(mustRead(t, schemaPath), `"_customer_"`) {
		t.Errorf("schema did not name collection _customer_:\n%s", mustRead(t, schemaPath))
	}
	if !strings.Contains(mustRead(t, modelPath), "type SystemCustomer struct") {
		t.Errorf("generated model missing SystemCustomer:\n%s", mustRead(t, modelPath))
	}
	if exists("core/shop/shop/model/customers.schema.model.go") {
		t.Error("model new kept anansi's .schema.model.go filename")
	}
}

func TestModelNew_ServiceResolutionErrors(t *testing.T) {
	resetModelFlags(t)

	t.Run("missing --module", func(t *testing.T) {
		resetModelFlags(t)
		newSyncProject(t)
		if err := modelNewCmd.RunE(modelNewCmd, []string{"customers"}); err == nil || !strings.Contains(err.Error(), "--module") {
			t.Fatalf("err = %v, want missing --module error", err)
		}
	})

	t.Run("multiple services require --service", func(t *testing.T) {
		resetModelFlags(t)
		newSyncProject(t)
		serviceNewEntity = ""
		if err := serviceNewCmd.RunE(serviceNewCmd, []string{"shop", "events"}); err != nil {
			t.Fatalf("add second service: %v", err)
		}
		modelNewModule = "shop"
		if err := modelNewCmd.RunE(modelNewCmd, []string{"customers"}); err == nil || !strings.Contains(err.Error(), "multiple services") {
			t.Fatalf("err = %v, want multiple services error", err)
		}
		modelNewService = "events"
		if err := modelNewCmd.RunE(modelNewCmd, []string{"customers"}); err != nil {
			t.Fatalf("model new with --service: %v", err)
		}
		if !exists("core/shop/events/model/customers.model.go") {
			t.Error("model new did not use the explicitly selected service")
		}
	})

	t.Run("no services", func(t *testing.T) {
		resetModelFlags(t)
		newCLIProject(t, `{"module":"example.com/app","core_dir":"core","modules_dir":"modules"}`)
		writeTestFile(t, "core/empty/module.go", "package empty\n")
		modelNewModule = "empty"
		if err := modelNewCmd.RunE(modelNewCmd, []string{"customers"}); err == nil || !strings.Contains(err.Error(), "has no services") {
			t.Fatalf("err = %v, want no services error", err)
		}
	})

	t.Run("already exists", func(t *testing.T) {
		resetModelFlags(t)
		newSyncProject(t)
		modelNewModule = "shop"
		modelNewService = "orders"
		if err := modelNewCmd.RunE(modelNewCmd, []string{"orders"}); err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("err = %v, want already exists error", err)
		}
	})
}

func TestMigrate_ModuleScoped(t *testing.T) {
	resetMigrateFlags(t)

	t.Run("check and dry run write nothing", func(t *testing.T) {
		resetMigrateFlags(t)
		newSyncProject(t)
		before := snapshot(t)
		migrateCheck = true
		err := MigrateCmd.RunE(MigrateCmd, nil)
		if err == nil || !strings.Contains(err.Error(), `module "shop"`) || !strings.Contains(err.Error(), "migrations needed") {
			t.Fatalf("err = %v, want module-scoped migrations-needed failure", err)
		}
		assertUnchanged(t, before)

		migrateCheck = false
		migrateDryRun = true
		if err := MigrateCmd.RunE(MigrateCmd, nil); err != nil {
			t.Fatal(err)
		}
		assertUnchanged(t, before)
	})

	t.Run("single module generates only its migrations", func(t *testing.T) {
		resetMigrateFlags(t)
		newSyncProject(t)
		if err := MigrateCmd.RunE(MigrateCmd, []string{"shop"}); err != nil {
			t.Fatalf("migrate shop: %v", err)
		}
		if !exists("core/shop/migrations/registry.go") || !exists("core/shop/migrations/schemas.lock.json") {
			t.Error("module migrations were not generated in the module directory")
		}
		if exists("schemas.lock.json") || exists("migrations") {
			t.Error("module migrations leaked to the project root")
		}
		migrateCheck = true
		if err := MigrateCmd.RunE(MigrateCmd, []string{"shop"}); err != nil {
			t.Fatalf("check after migrate: %v", err)
		}
	})

	t.Run("check reports every stale module", func(t *testing.T) {
		resetMigrateFlags(t)
		newSyncProject(t)
		if err := scaffoldModuleCmd.RunE(scaffoldModuleCmd, []string{"reports"}); err != nil {
			t.Fatalf("add second module: %v", err)
		}
		serviceNewEntity = ""
		if err := serviceNewCmd.RunE(serviceNewCmd, []string{"reports", "invoices"}); err != nil {
			t.Fatalf("add second service: %v", err)
		}
		migrateCheck = true
		err := MigrateCmd.RunE(MigrateCmd, nil)
		if err == nil || !strings.Contains(err.Error(), `module "shop"`) || !strings.Contains(err.Error(), `module "reports"`) {
			t.Fatalf("err = %v, want both stale modules named", err)
		}
	})

	t.Run("squash consolidates a collection in its module", func(t *testing.T) {
		resetMigrateFlags(t)
		newSyncProject(t)
		if err := MigrateCmd.RunE(MigrateCmd, nil); err != nil {
			t.Fatal(err)
		}
		// Add a field and migrate again so the collection has history to squash.
		var schema map[string]any
		if err := json.Unmarshal([]byte(mustRead(t, ordersSchema)), &schema); err != nil {
			t.Fatal(err)
		}
		schema["fields"].(map[string]any)["01a24000-e0a0-7398-9d61-f3eb8dd85491"] = map[string]any{
			"name": "notes", "type": "string",
		}
		raw, _ := json.MarshalIndent(schema, "", "  ")
		writeTestFile(t, ordersSchema, string(raw))
		if err := MigrateCmd.RunE(MigrateCmd, nil); err != nil {
			t.Fatalf("second migrate: %v", err)
		}
		migrateSquashModule = "shop"
		if err := migrateSquashCmd.RunE(migrateSquashCmd, []string{"_order_"}); err != nil {
			t.Fatalf("squash: %v", err)
		}
		if !strings.Contains(mustRead(t, "core/shop/migrations/registry.go"), "Squash") {
			t.Error("squash did not regenerate the module registry")
		}
	})
}

func TestMigrate_LegacyGlobalPath(t *testing.T) {
	resetMigrateFlags(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/legacy\n\ngo 1.27\n")
	writeTestFile(t, filepath.Join(dir, "hestia.json"), `{"module":"example.com/legacy","modules":["core/system"]}`)
	writeTestFile(t, filepath.Join(dir, "anansi.json"), `{"schema":{"glob":"core/system/**/*.schema.json","lockfile":"schemas.lock.json","migrations_dir":"core/internal/migrations"}}`)
	writeTestFile(t, filepath.Join(dir, "core", "system", "users", "model", "users.schema.json"),
		`{"name":"_user_","version":"1.0.0","fields":{"name":{"name":"name","type":"string"}}}`)
	t.Chdir(dir)

	if err := MigrateCmd.RunE(MigrateCmd, nil); err != nil {
		t.Fatalf("legacy migrate: %v", err)
	}
	if !exists("schemas.lock.json") || !exists("core/internal/migrations/registry.go") {
		t.Error("legacy migrate did not use the project-wide anansi paths")
	}
}

func TestModuleScopedValidation(t *testing.T) {
	t.Run("duplicate module names across core and modules dirs", func(t *testing.T) {
		newCLIProject(t, `{"module":"example.com/app","core_dir":"core","modules_dir":"modules"}`)
		writeTestFile(t, "core/dup/module.go", "package dup\n")
		writeTestFile(t, "modules/dup/module.go", "package dup\n")
		if _, err := newProject(".", false); err == nil || !strings.Contains(err.Error(), "duplicate module") {
			t.Fatalf("err = %v, want duplicate module error", err)
		}
	})

	t.Run("schema outside service model directory", func(t *testing.T) {
		newCLIProject(t, `{"module":"example.com/app","core_dir":"core","modules_dir":"modules"}`)
		writeTestFile(t, "core/shop/orders/orders.schema.json", `{"name":"_order_"}`)
		if _, err := newProject(".", false); err == nil || !strings.Contains(err.Error(), "outside the module service model layout") {
			t.Fatalf("err = %v, want layout error", err)
		}
	})

	t.Run("collection names unique across modules", func(t *testing.T) {
		newCLIProject(t, `{"module":"example.com/app","core_dir":"core","modules_dir":"modules"}`)
		writeTestFile(t, "core/a/module.go", "package a\n")
		writeTestFile(t, "modules/b/module.go", "package b\n")
		writeTestFile(t, "core/a/svc/model/a.schema.json", `{"name":"_same_"}`)
		writeTestFile(t, "modules/b/svc/model/b.schema.json", `{"name":"_same_"}`)
		if _, err := newProject(".", false); err == nil || !strings.Contains(err.Error(), "defined in both module") {
			t.Fatalf("err = %v, want duplicate collection error", err)
		}
	})

	t.Run("missing module directory", func(t *testing.T) {
		newCLIProject(t, `{"module":"example.com/app","core_dir":"core","modules_dir":"modules"}`)
		if err := os.RemoveAll("modules"); err != nil {
			t.Fatal(err)
		}
		if _, err := newProject(".", false); err != nil {
			t.Fatalf("absent optional modules dir should be tolerated: %v", err)
		}
	})
}
