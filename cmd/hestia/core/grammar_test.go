package core

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// The canonical grammar: add/generate/remove with positional
// <module> <service> [<name>] addressing.

// newRootForTest mounts hestia's own commands the way cmd/hestia/main.go
// does, minus the anansi-mounted commands (agents, codegen).
func newRootForTest() *cobra.Command {
	root := &cobra.Command{Use: "hestia"}
	root.AddCommand(InitCmd)
	root.AddCommand(AddCmd)
	root.AddCommand(GenerateCmd)
	root.AddCommand(RemoveCmd)
	root.AddCommand(UseCmd)
	root.AddCommand(UnuseCmd)
	root.AddCommand(MigrateCmd)
	root.AddCommand(SyncCmd)
	root.AddCommand(ServiceCmd)
	root.AddCommand(ModelCmd)
	return root
}

func TestAddService_ScaffoldsPingHandlerAndModel(t *testing.T) {
	newSyncProject(t)

	// A second service in the same module exercises the full scaffold.
	if err := addServiceCmd.RunE(addServiceCmd, []string{"shop", "events"}); err != nil {
		t.Fatalf("add service: %v", err)
	}
	for _, path := range []string{
		"core/shop/events/service.go",
		"core/shop/events/handler.go",
		"core/shop/events/registrations.go",
		"core/shop/events/policies.go",
		"core/shop/events/sanitization.go",
		"core/shop/events/model/events.schema.json",
		"core/shop/events/model/events.model.go",
	} {
		if !exists(path) {
			t.Errorf("missing scaffolded file %s", path)
		}
	}
	regSrc := mustRead(t, "core/shop/events/registrations.go")
	if !strings.Contains(regSrc, `Name:        "shop:events:ping:check"`) {
		t.Errorf("registrations.go missing the ping registration:\n%s", regSrc)
	}
	svcSrc := mustRead(t, "core/shop/events/service.go")
	if !strings.Contains(svcSrc, "model *model.SystemEvents") {
		t.Errorf("service.go missing the model field:\n%s", svcSrc)
	}

	collectorSrc := mustRead(t, "core/shop/services.go")
	if !strings.Contains(collectorSrc, "events.RegisterService") || !strings.Contains(collectorSrc, "orders.RegisterService") {
		t.Errorf("module collector missing a service:\n%s", collectorSrc)
	}
}

func TestAddService_NoModel(t *testing.T) {
	newSyncProject(t)
	addServiceNoModel = true
	t.Cleanup(func() { addServiceNoModel = false })

	if err := addServiceCmd.RunE(addServiceCmd, []string{"shop", "events"}); err != nil {
		t.Fatalf("add service: %v", err)
	}
	if exists("core/shop/events/model") {
		t.Error("--no-model must skip the model package")
	}
	svcSrc := mustRead(t, "core/shop/events/service.go")
	if !strings.Contains(svcSrc, "type EventsService struct{}") {
		t.Errorf("service.go missing the model-less struct:\n%s", svcSrc)
	}
}

func TestAddService_AlreadyExists(t *testing.T) {
	newSyncProject(t)
	if err := addServiceCmd.RunE(addServiceCmd, []string{"shop", "orders"}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("err = %v, want already exists", err)
	}
}

func TestGenerateService_Regenerates(t *testing.T) {
	newSyncProject(t)
	if err := os.Remove("core/shop/orders/registrations.go"); err != nil {
		t.Fatal(err)
	}
	if err := generateServiceCmd.RunE(generateServiceCmd, []string{"shop", "orders"}); err != nil {
		t.Fatalf("generate service: %v", err)
	}
	if !exists("core/shop/orders/registrations.go") {
		t.Error("registrations.go was not regenerated")
	}
}

func TestGenerateServices_All(t *testing.T) {
	newSyncProject(t)
	// regenerateAllServices only visits services that already carry a
	// registrations.go, so corrupt it instead of deleting it.
	writeTestFile(t, "core/shop/orders/registrations.go", "package orders\n")
	if err := generateServicesCmd.RunE(generateServicesCmd, nil); err != nil {
		t.Fatalf("generate services: %v", err)
	}
	if regSrc := mustRead(t, "core/shop/orders/registrations.go"); !strings.Contains(regSrc, `Name:        "shop:orders:ping:check"`) {
		t.Errorf("registrations.go was not regenerated:\n%s", regSrc)
	}
}

func TestGenerateServices_NoModulesIsNotAnError(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeTestFile(t, "go.mod", "module example.com/fresh\n\ngo 1.27\n")
	writeTestFile(t, "hestia.json", `{"module":"example.com/fresh","core_dir":"core","modules_dir":"modules"}`)
	if err := generateServicesCmd.RunE(generateServicesCmd, nil); err != nil {
		t.Fatalf("generate services on a module-free project: %v", err)
	}
}

func TestRemoveService(t *testing.T) {
	newSyncProject(t)
	if err := removeServiceCmd.RunE(removeServiceCmd, []string{"shop", "orders"}); err != nil {
		t.Fatalf("remove service: %v", err)
	}
	if exists("core/shop/orders") {
		t.Error("the service directory was not removed")
	}
	collectorSrc := mustRead(t, "core/shop/services.go")
	if strings.Contains(collectorSrc, "orders") {
		t.Errorf("the module collector still references the removed service:\n%s", collectorSrc)
	}
}

func TestRemoveService_NotFound(t *testing.T) {
	newSyncProject(t)
	if err := removeServiceCmd.RunE(removeServiceCmd, []string{"shop", "nope"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestRemoveModel(t *testing.T) {
	newSyncProject(t)
	if err := removeModelCmd.RunE(removeModelCmd, []string{"shop", "orders", "orders"}); err != nil {
		t.Fatalf("remove model: %v", err)
	}
	if exists("core/shop/orders/model/orders.schema.json") || exists("core/shop/orders/model/orders.model.go") {
		t.Error("the schema or the generated model was not removed")
	}
}

func TestRemoveModel_InfersSingleService(t *testing.T) {
	newSyncProject(t)
	// The 2-arg form: the module's only service is inferred.
	if err := removeModelCmd.RunE(removeModelCmd, []string{"shop", "orders"}); err != nil {
		t.Fatalf("remove model: %v", err)
	}
	if exists("core/shop/orders/model/orders.schema.json") {
		t.Error("the schema was not removed")
	}
}

func TestRemoveService_RequiresTheFullAddress(t *testing.T) {
	// remove service keeps its full <module> <service> address: the module's
	// service list is the thing being edited, so guessing is worse than typing.
	// (Arg validation is exercised through the Args validator; RunE assumes it.)
	newSyncProject(t)
	if err := removeServiceCmd.Args(removeServiceCmd, []string{"shop"}); err == nil || !strings.Contains(err.Error(), "accepts 2 arg") {
		t.Fatalf("err = %v, want the usage error for a missing service positional", err)
	}
}

func TestRemoveModel_NotFound(t *testing.T) {
	newSyncProject(t)
	if err := removeModelCmd.RunE(removeModelCmd, []string{"shop", "orders", "nope"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want not found", err)
	}
}

// The deprecated spellings forward to their canonical replacements.
func TestDeprecatedShims_Forward(t *testing.T) {
	t.Run("service new scaffolds like add service", func(t *testing.T) {
		newSyncProject(t)
		serviceNewEntity, serviceNewModel = "", true
		t.Cleanup(func() { serviceNewEntity, serviceNewModel = "", true })
		if err := serviceNewCmd.RunE(serviceNewCmd, []string{"shop", "events"}); err != nil {
			t.Fatalf("service new: %v", err)
		}
		if !exists("core/shop/events/service.go") || !exists("core/shop/events/handler.go") {
			t.Error("the shim did not scaffold like 'hestia add service'")
		}
	})

	t.Run("service generate --all behaves like generate services", func(t *testing.T) {
		newSyncProject(t)
		writeTestFile(t, "core/shop/orders/registrations.go", "package orders\n")
		serviceGenerateAll = true
		t.Cleanup(func() { serviceGenerateAll = false })
		if err := serviceGenerateCmd.RunE(serviceGenerateCmd, nil); err != nil {
			t.Fatalf("service generate --all: %v", err)
		}
		if regSrc := mustRead(t, "core/shop/orders/registrations.go"); !strings.Contains(regSrc, `Name:        "shop:orders:ping:check"`) {
			t.Errorf("registrations.go was not regenerated:\n%s", regSrc)
		}
	})

	t.Run("model new behaves like add model", func(t *testing.T) {
		newSyncProject(t)
		modelNewModule, modelNewService, modelNewEntity = "shop", "orders", ""
		t.Cleanup(func() { modelNewModule, modelNewService, modelNewEntity = "", "", "" })
		if err := modelNewCmd.RunE(modelNewCmd, []string{"customers"}); err != nil {
			t.Fatalf("model new: %v", err)
		}
		if !exists("core/shop/orders/model/customers.model.go") {
			t.Error("the shim did not create the model like 'hestia add model'")
		}
	})

	t.Run("model new without --module", func(t *testing.T) {
		newSyncProject(t)
		if err := modelNewCmd.RunE(modelNewCmd, []string{"customers"}); err == nil || !strings.Contains(err.Error(), "missing --module") {
			t.Fatalf("err = %v, want missing --module", err)
		}
	})
}

// The help surface shows the canonical verb-first tree and hides both the
// deprecated groups and the library-internal features generator.
func TestCommandTree_Surface(t *testing.T) {
	root := newRootForTest()
	var visible, hidden []string
	for _, c := range root.Commands() {
		if c.Name() == "help" || c.Name() == "completion" {
			continue
		}
		if c.Hidden {
			hidden = append(hidden, c.Name())
			continue
		}
		visible = append(visible, c.Name())
	}

	want := []string{"add", "generate", "init", "migrate", "remove", "sync", "unuse", "use"}
	// anansi's mounted commands (agents, codegen) are appended by main; here
	// only hestia's own commands are mounted.
	if len(visible) != len(want) {
		t.Fatalf("visible commands = %v, want %v", visible, want)
	}
	for i := range want {
		if visible[i] != want[i] {
			t.Fatalf("visible commands = %v, want %v (cobra sorts alphabetically)", visible, want)
		}
	}
	for _, name := range []string{"service", "model"} {
		found := false
		for _, h := range hidden {
			if h == name {
				found = true
			}
		}
		if !found {
			t.Errorf("%q should be hidden (deprecated spelling) but is visible", name)
		}
	}

	findSub := func(c *cobra.Command, name string) *cobra.Command {
		for _, sub := range c.Commands() {
			if sub.Name() == name {
				return sub
			}
		}
		return nil
	}

	for _, c := range root.Commands() {
		switch c.Name() {
		case "add":
			for _, sub := range c.Commands() {
				if sub.Hidden {
					t.Errorf("add %s should be visible", sub.Name())
				}
			}
			for _, name := range []string{"cmd", "module", "service", "model"} {
				if findSub(c, name) == nil {
					t.Errorf("add is missing the %q subcommand", name)
				}
			}
		case "remove":
			for _, name := range []string{"module", "service", "model"} {
				if findSub(c, name) == nil {
					t.Errorf("remove is missing the %q subcommand", name)
				}
			}
		case "generate":
			features := findSub(c, "features")
			if features == nil {
				t.Fatal("generate features must stay mounted (hidden) for library development")
			}
			if !features.Hidden {
				t.Error("generate features should be hidden from users")
			}
			for _, name := range []string{"modules", "service", "services", "routes", "sdk"} {
				if findSub(c, name) == nil {
					t.Errorf("generate is missing the %q subcommand", name)
				}
			}
		}
	}
}
