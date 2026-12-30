# Framework Directory Layout

## Consumer Project

A Hestia project follows a strict directory layout. The CLI enforces this structure so that tooling, code generation, and migrations work consistently.

```
.
├── hestia.json                        # project config
├── go.mod
├── core/                              # shared modules, always loaded
│   └── <module-name>/
│       ├── module.go                  # Name(), Migrate(), Setup(), Capabilities()
│       ├── migrations/
│       │   ├── schemas.lock.json
│       │   ├── registry.go
│       │   └── <uuid>__<collection>__<bump>.go
│       └── <service-name>/
│           ├── handler.go
│           ├── service.go
│           └── model/
│               └── <entity>.schema.json
├── modules/                           # feature modules, per-command
│   └── <module-name>/
│       ├── module.go
│       ├── migrations/
│       └── <service-name>/
│           ├── handler.go
│           ├── service.go
│           └── model/
│               └── <entity>.schema.json
├── cmd/
│   └── <name>/
│       └── main.go
└── internal/
    └── autogen/
```

Two module directories exist by convention:

- **`core/`** holds default/shared modules that every command loads. `hestia add module` creates modules here by default, and they are always registered before any feature module.
- **`modules/`** holds opt-in feature modules (`hestia add module --feature`). Each command declares which feature modules it uses in `hestia.json`.

## Module Structure

Every module is self-contained. Schemas, generated code, and migrations live inside the module — nothing is shared across module boundaries.

```
<module-name>/
├── module.go                         # Migrate(), Setup(), Capabilities()
├── migrations/
│   ├── schemas.lock.json             # module-owned lockfile
│   ├── registry.go                   # generated
│   └── <uuid>__<collection>__<bump>.go
└── <service-name>/
    ├── handler.go                    # @hestia.register annotated handlers
    ├── service.go                    # service struct + constructor
    ├── registrations.go              # generated
    ├── policies.go                   # generated
    ├── sanitization.go               # seed file, author-owned
    └── model/
        ├── <entity>.schema.json      # schema definition
        ├── <entity>.model.go         # generated
        └── data_transfer_objects.go  # input/output types
```

### `module.go` — The Entry Point

Implements the `abstract.Module` interface. The runtime calls `Migrate()` in dependency order before any module's `Setup()`, then `Setup()` registers service providers, then `Capabilities()` after the container is sealed collects message registrations.

```go
package notifications

import (
    "context"
    "github.com/asaidimu/go-anansi/v8/core/persistence/base"
    "github.com/asaidimu/hestia/core/abstract"
    module "github.com/asaidimu/hestia/core/runtime/module"
    "github.com/user/myapp/modules/notifications/alerts"
    "github.com/user/myapp/modules/notifications/migrations"
)

type Module struct{ module.BaseModule }

func (m Module) Name() string { return "notifications" }

func (m Module) Migrate(ctx context.Context, p base.Persistence) error {
    return migrations.Apply(ctx, p)
}

func (m Module) Setup(ctx context.Context, rt abstract.Container) error {
    return alerts.RegisterService(rt)
}

func (m Module) Capabilities(rt abstract.Container) ([]abstract.Capability, error) {
    regs, err := alerts.Registrations(rt)
    if err != nil {
        return nil, err
    }
    return []abstract.Capability{
        {Name: "notifications", Messages: regs},
    }, nil
}
```

A module with multiple services calls each service's `RegisterService()` in `Setup()` and each `Registrations()` in `Capabilities()`.

### `handler.go` — The Author's Code

The developer writes service methods annotated with `@hestia.register`. These annotations drive code generation.

```go
package alerts

import (
    "context"
    "github.com/asaidimu/hestia/core/abstract"
    "github.com/user/myapp/modules/notifications/alerts/model"
)

type AlertsService struct{}

func NewAlertsService(rt abstract.Container) (*AlertsService, error) {
    return &AlertsService{}, nil
}

// CreateAlert creates a new notification alert.
//
// @hestia.register(
//   name="notifications:alerts:create",
//   intent="create",
//   rule="authenticated",
//   description="Create a new alert",
// )
func (s *AlertsService) CreateAlert(ctx context.Context, msg abstract.Message, input *model.CreateAlertInput) (*model.Alert, error) {
    // handler logic
}
```

Method signature is fixed: `(ctx, msg, input) -> (output, error)` or `(ctx, msg, input) -> error`.

The `@hestia.register` attributes:
- `name` — route name, pattern `<module>:<service>:<resource>:<action>`
- `intent` — CRUD intent: `create`, `read`, `update`, `delete`
- `rule` — IAM policy binding key
- `description` — human-readable description
- `resource_id` — which input field is the document ID (optional)

### `registrations.go` — Generated

Produced by `hestia service generate` from `@hestia.register` annotations. Contains `RegisterService()` and `Registrations()`.

```go
// Code generated by cmd/hestia service generate. DO NOT EDIT.

package alerts

import (
    "github.com/asaidimu/hestia/core/abstract"
    dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
    "github.com/user/myapp/modules/notifications/alerts/model"
)

func RegisterService(rt abstract.Container) error {
    return abstract.Register[*AlertsService](rt, func(c abstract.Container) (*AlertsService, error) {
        return NewAlertsService(c)
    })
}

func Registrations(rt abstract.Container) ([]abstract.MessageRegistration, error) {
    s := abstract.MustResolve[*AlertsService](rt)
    return []abstract.MessageRegistration{
        {
            Name:        "notifications:alerts:create",
            Description: "Create a new alert",
            Intent:      abstract.Create,
            Enabled:     true,
            Input:       abstract.Input{Schema: dispatch.SchemaFromTypeWithTag[model.CreateAlertInput]("input")},
            Output:      dispatch.SchemaFromType[model.Alert](),
            Handler:     dispatch.HandleDocument[model.CreateAlertInput, *model.Alert](s.CreateAlert),
        },
    }, nil
}
```

### `policies.go` — Generated

Maps each route to an IAM rule. Also produced by `hestia service generate`.

```go
// Code generated by cmd/hestia service generate. DO NOT EDIT.

package alerts

import "github.com/asaidimu/hestia/core/system/policies"

func Policies() []policies.Binding {
    return []policies.Binding{
        {Name: "notifications:alerts:create", RuleKey: "authenticated", Description: "Create a new alert"},
    }
}
```

### `sanitization.go` — Seed File

Written once by the author. Defines which fields to redact in responses. Never overwritten by code generation.

```go
package alerts

import "github.com/asaidimu/go-anansi/v8/core/sanitize"

func SanitizationRules() *sanitize.FieldMaskConfig {
    return &sanitize.FieldMaskConfig{
        DefaultPolicy: sanitize.MaskPreserve,
        Fields: map[string]sanitize.MaskedFieldPolicy{
            "secret_key": sanitize.MaskRedact,
        },
    }
}
```

### `model/` — Schema and Types

**`<entity>.schema.json`** — defines the collection shape:

```json
{
  "name": "notifications_alerts",
  "version": "1.0.0",
  "fields": {
    "title": { "type": "string", "required": true },
    "body": { "type": "string" },
    "read": { "type": "boolean", "default": false }
  },
  "indexes": [
    { "name": "by_user", "fields": ["user_id"] }
  ]
}
```

**`<entity>.model.go`** — generated from the schema by go-anansi codegen (hestia renames anansi's `<entity>.schema.model.go` output). Provides `InitModel()`, CRUD methods, query helpers, and document types.

**`data_transfer_objects.go`** — input/output types for handlers:

```go
package model

type CreateAlertInput struct {
    Title string  `json:"title"`
    Body  *string `json:"body,omitempty"`
}

type Alert struct {
    ID    string  `json:"id"`
    Title string  `json:"title"`
    Body  *string `json:"body,omitempty"`
    Read  bool    `json:"read"`
}
```

### `<module>/migrations/` — Module-Owned Migrations

Each module owns a `migrations/` directory containing its `schemas.lock.json`,
generated migration files, and generated `registry.go` exposing `Apply(ctx, p)`.
The developer edits service `<entity>.schema.json` files, then runs `hestia
migrate <module>` (or `hestia sync`) to normalize schemas and produce migration
files. `hestia model new` creates a service schema and its generated model.

```
<module>/migrations/
├── schemas.lock.json
├── registry.go                     # generated by hestia migrate
└── <uuid>__alerts__major.go        # generated from a schema diff
```

The generated migration file contains:
- UUID-based filename (e.g., `01a0476f-a2fd-74a8-83ef-b52ead1a28e8__alerts__major.go`)
- Embedded target schema as JSON
- `MigrationPlan` with `Description`, `Target`, `VersionBump`, `Transformer`
- `Transformer` has a `panic("implement transformer")` stub — author fills in only when data transformation is needed

There is no centralized migration directory: each module carries its own
lockfile and registry, and collection names must be unique across modules.

## Migration

### Module `Migrate` Method

`abstract.Module` includes `Migrate(ctx context.Context, p base.Persistence) error`.
Generated `module.go` files delegate to the module's migrations package:

```go
func (m Module) Migrate(ctx context.Context, p base.Persistence) error {
    return migrations.Apply(ctx, p)
}
```

`module.BaseModule` provides a no-op `Migrate` for modules without migrations.

### Command Registries Select Modules Only

Each command's generated `internal/autogen/modules.go` function returns only the
modules that command loads (core modules first, then feature modules from
`uses`). No separate migration lists are needed because each module carries its
own `Migrate`:

```go
// internal/autogen/modules.go
package autogen

import (
    hestia "github.com/asaidimu/hestia/core"
    "github.com/user/myapp/core/tenants"
    "github.com/user/myapp/modules/notifications"
)

func ApiModules() []hestia.Module {
    return []hestia.Module{
        tenants.Module{},
        notifications.Module{},
    }
}
```

### Boot-Time Application

`RegisterModules` runs each selected module's `Migrate(ctx, p)` in topological
dependency order before any module's `Setup`. An unused feature module is not
imported by that command's registry, so its migration package and collections
stay out of that binary. Apply handles creating collections from the first
migration's target schema and applying pending migrations in order.

## Config (`hestia.json`)

```json
{
  "module": "github.com/user/myapp",
  "core_dir": "core",
  "modules_dir": "modules",
  "autogen": "internal/autogen",
  "commands": {
    "api": {
      "entry": "cmd/api/main.go",
      "uses": ["notifications"]
    }
  }
}
```

| Field | Default | Purpose |
|---|---|---|
| `module` | auto-detected | Go module import path |
| `core_dir` | `"core"` | Default/shared modules directory (loaded by every command) |
| `modules_dir` | `"modules"` | Opt-in feature modules directory |
| `autogen` | `"internal/autogen"` | Generated code output |
| `commands` | `{}` | Named entry points with module dependencies |

Each command declares which feature modules it uses. Core modules are always loaded implicitly.

## Getting Started

Create a new project and initialise it in one step:

```bash
mkdir myapp && cd myapp
hestia init github.com/user/myapp
```

This produces:

```
myapp/
├── hestia.json
├── go.mod
├── go.sum
├── core/
├── modules/
├── cmd/
│   └── myapp/
│       └── main.go
└── internal/
    └── autogen/
        └── modules.go
```

`hestia init` runs `go mod init`, scaffolds the directory structure, generates the entry point and module registry, and runs `go mod tidy`. The project is ready to build.

## Adding a Command

```bash
hestia add cmd worker
```

**Creates `cmd/worker/main.go`:**

```go
package main

import (
    "os"

    hestia "github.com/asaidimu/hestia/core"
    "github.com/user/myapp/internal/autogen"
)

var version = "dev"

func main() {
    app, err := hestia.Setup(hestia.SetupConfig{
        Version:     version,
        ProjectName: "worker",
        Modules:     autogen.WorkerModules(),
    })
    if err != nil {
        panic(err)
    }
    if err := app.Start(); err != nil {
        panic(err)
    }
    defer app.Close()
    os.Stdout.Sync()
    select {}
}
```

**Updates `hestia.json`:**

```json
{
  "commands": {
    "worker": {
      "entry": "cmd/worker/main.go",
      "uses": []
    }
  }
}
```

**Updates `internal/autogen/modules.go` with `WorkerModules()`:**

```go
package autogen

import "github.com/asaidimu/hestia/core"

func WorkerModules() []hestia.Module {
    return nil
}
```

The single generated registry file contains one function per command. Core modules appear first in every function, followed by that command's feature modules from `uses` in order.

## Adding a Module

```bash
hestia add module tenants
```

Creates a default core module at `core/tenants/` with a stub handler. Core modules are loaded by every command automatically, so every command function in `internal/autogen/modules.go` is regenerated to include it first.

To add an opt-in feature module instead:

```bash
hestia add module --feature notifications --cmd api
```

Creates the module at `modules/notifications/` and adds it to `api`'s `uses` list. With exactly one command, `--cmd` may be omitted; with multiple commands it is required. The project's single `internal/autogen/modules.go` is regenerated with the module included in the chosen command's function.

## Using a Module in a Command

```bash
hestia use api notifications workflows
```

Adds `notifications` and `workflows` to the `api` command's `uses` list in `hestia.json`. Then regenerates `internal/autogen/modules.go` to include them in `ApiModules()`.

```bash
hestia unuse api notifications
```

Removes `notifications` from the `api` command's `uses` list. Then regenerates `internal/autogen/modules.go` to exclude it from `ApiModules()`.

## Module Regeneration

When a module is added or removed, `internal/autogen/modules.go` is regenerated with one `<Command>Modules()` function per command. Each function returns modules in order: core modules first, then that command's feature modules from `uses`.

Given this config:

```json
{
  "commands": {
    "api": { "uses": ["notifications"] },
    "worker": { "uses": ["workflows"] }
  }
}
```

And core modules `tenants` and `billing`, the single `internal/autogen/modules.go`
contains one function per command:

```go
package autogen

import (
    hestia "github.com/asaidimu/hestia/core"
    "github.com/user/myapp/core/tenants"
    "github.com/user/myapp/core/billing"
    "github.com/user/myapp/modules/notifications"
    "github.com/user/myapp/modules/workflows"
)

func ApiModules() []hestia.Module {
    return []hestia.Module{
        tenants.Module{},
        billing.Module{},
        notifications.Module{},
    }
}

func WorkerModules() []hestia.Module {
    return []hestia.Module{
        tenants.Module{},
        billing.Module{},
        workflows.Module{},
    }
}
```

Core modules always appear first; feature modules follow in the order listed in
`uses`. A feature module omitted from `uses` is not imported by that command
binary and its migrations never run there.

## Migration Workflow

Migration generation is triggered by schema changes, not annotation changes.

```bash
hestia model new <name> --module=<module> [--service=<service>] [--entity=<entity>]
hestia migrate [module] [--check|--dry-run]
hestia migrate squash <collection> --module=<module>
hestia sync
```

`hestia migrate <module>` normalizes the module's service schemas and generates
migration files plus `registry.go` and `schemas.lock.json` in the module's
`migrations/` directory. `hestia migrate` with no argument runs every module.
The developer then implements only the generated `Transformer` function when
data transformation is needed.

`hestia service generate` never touches migrations. `hestia sync` runs migrate
for all modules, model codegen (`<entity>.model.go`), service wiring, and the
single module registry in that order; `--check` fails if any module's migrations
are stale.
