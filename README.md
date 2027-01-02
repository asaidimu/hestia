# hestia

> An embedded application kernel for Go — provides persistence, auth, policies, blobs, notifications, scheduling, and audit as library primitives, not as a standalone server.

[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE.md)
[![npm](https://img.shields.io/badge/npm-%40asaidimu%2Fhestia-CB3837?logo=npm&logoColor=white)](https://www.npmjs.com/package/@asaidimu/hestia)

**hestia** is not a web server, API server, or standalone daemon. It is a Go library you embed into your application. It turns a message-routing kernel into a full-featured application runtime — authentication, authorization, schema-driven persistence, blob storage, notifications, scheduling, audit logging, and a modular feature system — all in a single binary with zero external service dependencies. You decide what interfaces to expose (HTTP, CLI, Wails desktop, or your own).

> **Alpha — active development.** APIs, schemas, configuration, and tooling are changing rapidly and may break between releases. Pin versions and treat current docs as snapshots. Not yet recommended for production use.

---

## Quick Links

- [Overview & Features](#overview--features)
- [Installation & Setup](#installation--setup)
- [Usage Documentation](#usage-documentation)
- [Project Architecture](#project-architecture)
- [Development & Contributing](#development--contributing)
- [Troubleshooting & FAQ](#troubleshooting--faq)
- [License](#license)

---

## Overview & Features

### What hestia Is

hestia is an **application kernel** — a library that provides the foundational services your application needs, without prescribing how you expose them. Embed it in a web server, a CLI tool, a desktop app via Wails, an IoT firmware, or a mobile backend. The kernel handles:

- **Persistence** — schema-driven document store (SQLite embedded, pluggable to Postgres) with migrations, codegen, and live-change event bus
- **Identity & Access** — session-based auth (JWT + HTTP-only cookies), API key management, CEL-based policy rules, rate limiting, and throttling
- **Data Services** — dynamic schema-declared collections (runtime-registered schemas, Firestore-style CRUD), namespaced blob storage with resumable uploads
- **System Services** — notifications (SMTP), cron-based scheduling, audit logging, runtime settings, multi-tenant isolation, self-update

You wire hestia into your application, register your own modules alongside the built-in ones, and choose which interfaces to attach. The kernel does the rest.

### Key Features

- **Embedded Kernel** — a Go library, not a standalone server. You embed it and control the lifecycle.
- **Schema-Driven Persistence** — declare data models as `.schema.json` files; migrations, model structs, and DTOs are generated automatically.
- **Message-Routing Core** — every operation is a named message (`module:feature:scope:action`). HTTP routes, CLI commands, permission scopes, and SDK method names are all mechanically derived from the message name. No manual route registration.
- **Modular Architecture** — the built-in system module provides auth, users, API keys, policies, blobs, collections, operations, audit, notifications, schedules, settings, and tenants. You add your own modules via `SetupConfig.Modules`.
- **Pluggable Interfaces** — attach HTTP (fasthttp), CLI (cobra), Wails desktop, or build your own transport against the `runtime.Interface` contract.
- **Policy-Based Access Control** — CEL expressions for fine-grained authorization, with live rule compilation and hot-reload.
- **TypeScript Client SDK** — `@asaidimu/hestia` mirrors the Go API over HTTP with reactive stores, auto-refresh JWT handling, and observable pagination.
- **Zero External Services** — SQLite embedded in-process, no Redis, no separate database process. Everything runs in a single binary.

---

## Installation & Setup

### Prerequisites

- Go >= 1.27
- C compiler (for `mattn/go-sqlite3` CGo bindings)
- Node.js / Bun (for the TypeScript client SDK)

### Go Library

```bash
go get github.com/asaidimu/hestia
```

### CLI Tool (scaffolding & codegen)

```bash
go install github.com/asaidimu/hestia/cmd/hestia@latest
```

### TypeScript Client SDK

```bash
npm install @asaidimu/hestia
# or
bun add @asaidimu/hestia
```

### Minimal Entry Point

```go
package main

import (
    "os"

    hestia "github.com/asaidimu/hestia/core"
)

func main() {
    app, err := hestia.Setup(hestia.SetupConfig{
        ProjectName:   "myapp",
        SessionSecret: "change-me",
    })
    if err != nil {
        panic(err)
    }
    if err := app.Start(); err != nil {
        panic(err)
    }
    defer app.Close()

    os.Stdout.Sync()
    select {} // block forever; app runs in background
}
```

`Setup` loads configuration from the environment (or `.env`), boots the built-in system module (running its migrations before its setup), registers your modules (each module's `Migrate` runs before any module's `Setup`), and returns an `Application` you control. You decide which interfaces to attach and when to start.

### Configuration

`Setup` loads configuration with precedence **compiled/defaults < `.env.dev` < `.env` < process/shell env** (files loaded via godotenv only set keys not already present; `SetupConfig` fields set in code override loaded/env values, and a final env re-apply ensures process/shell env still wins over `SetupConfig`).

| Var | Default | Description |
|---|---|---|
| `SESSION_SECRET` | — | HMAC-SHA256 signing key (required, or set via `SetupConfig.SessionSecret`) |
| `HESTIA_RUN_MODE` | `remote` | Dispatcher-chain security posture: `remote` (full server chain) or `local` (desktop/single-user, no `secure`/`ratelimit`/`throttle`) |
| `PORT` | `8090` | HTTP port |
| `API_PREFIX` | `/api` | URL prefix for the HTTP API |
| `APP_DATA_DIR` | `~/.local/share/<project>` | All persistent state (DB, logs, blobs) |
| `DB_PATH` | `<data_dir>/<project>.db` | SQLite file path; `:memory:` for in-memory |
| `BLOBS_DIR` | `<data_dir>/blobs` | Blob file storage root |
| `BCRYPT_COST` | `12` | Password hashing cost (4–31) |
| `SESSION_TTL` | `8h` | Absolute session lifetime |
| `SESSION_IDLE_TTL` | `30m` | Session idle timeout |
| `SESSION_REFRESH_TTL` | `15m` | Sliding-window cookie refresh threshold |
| `ALLOWED_ORIGINS` | `""` | Comma-separated CORS origins |
| `FORCE_BOOTSTRAPPED` | `false` | Skip the bootstrap flow |
| `LOG_PATH` | `<data_dir>/server.log` | Log file path |
| `LOG_MAX_SIZE` | `100` | Log rotation size (MB) |
| `LOG_MAX_AGE` | `30` | Log retention (days) |
| `SMTP_HOST` | — | Outbound mail (notifications) |
| `SMTP_PORT` | — | SMTP port |

See `core/hestia.go:146` for the full `SetupConfig` struct.

---

## Usage Documentation

### Basic Usage — Web Server

```go
app, err := hestia.Setup(hestia.SetupConfig{
    ProjectName:   "myapp",
    SessionSecret: "change-me",
})
if err != nil {
    log.Fatal(err)
}

// Attach an HTTP interface
http := app.NewHTTPInterface(http.Config{
    Addr: ":8090",
})
app.AddInterface(http)

if err := app.Start(); err != nil {
    log.Fatal(err)
}
defer app.Close()

select {}
```

### Basic Usage — Desktop App (Wails v3)

Desktop apps opt into **local run mode** explicitly. Local mode omits the
server-only `secure`, `ratelimit`, and `throttle` dispatcher links and injects
the declared local admin identity instead — no login session is required.

```go
app, err := wails.Setup(wails.SetupConfig{
    Hestia: hestia.SetupConfig{
        ProjectName:       "myapp",
        ForceBootstrapped: true,
        AdminEmail:        "admin@myapp.local",
        AdminPassword:     "change-me",
        // Modules: mymodules,
    },
    Desktop: application.Options{Name: "My App"},
    Assets:  assets, // embedded frontend/dist
    Window: &application.WebviewWindowOptions{
        Title:  "My App",
        Width:  1200,
        Height: 800,
    },
})
if err != nil {
    log.Fatal(err)
}
defer app.Close()

if err := app.Run(); err != nil {
    log.Fatal(err)
}
```

`wails.Setup` boots Hestia in local mode with embedded SQLite, replaces the
default HTTP/CLI interfaces with Wails' asset server, installs the `/api`
middleware, service bindings, native blob stream and token file route, then
starts module lifecycle hooks in `Run` and stops them on app shutdown.

Advanced wiring can use `wails.NewForApp(app, wails.Options{})` to derive an
adapter, then `wails.Attach(desktop, adapter)` with a hand-built
`application.New`.

`RunModeRemote` (the default) keeps the full server chain. Local mode also
refuses non-loopback HTTP binds, so an unauthenticated API cannot be exposed on
the LAN by accident.

### Basic Usage — With Custom Modules

```go
app, err := hestia.Setup(hestia.SetupConfig{
    ProjectName:   "myapp",
    SessionSecret: "change-me",
    Modules: []hestia.Module{
        mymodule.New(),
        billingmodule.New(),
    },
})
```

### Client SDK

```ts
import { HestiaClient } from "@asaidimu/hestia"

const api = new HestiaClient({ baseUrl: "http://localhost:8090" })

// Login
await api.auth.login("admin@test.local", "password123")

// List users
const { data: users } = await api.users.find()

// Dynamic collections
const docs = api.collection<Article>("articles")
await docs.create({ title: "Hello World" })

// Reactive pagination
const pager = api.users.page()
pager.subscribe((page) => render(page.data))
await pager.resize(50, 1)
```

Downstream modules can extend the client route table without implementing a
custom `Transport`. Generate route metadata for your own modules with
`hestia generate routes` (it emits extension routes only by default), then pass
the table as the fifth `HttpTransport` argument. Configure the default output
path in `hestia.json` with `"routes": { "out": "web/src/routes.gen.ts" }` (the
short form `"routes": "web/src/routes.gen.ts"` also works); `--out` overrides
it, and unset defaults to `routes.gen.ts`.

```ts
import { HestiaClient, HttpTransport, type RouteName } from "@asaidimu/hestia"
import { APP_ROUTES, type AppRouteName } from "./routes.gen"

const transport = new HttpTransport<RouteName | AppRouteName>(
  "http://localhost:8090",
  "/api",
  undefined,
  undefined,
  APP_ROUTES,
)
const api = new HestiaClient<RouteName | AppRouteName>({
  baseUrl: "http://localhost:8090",
  transport,
})

// Dispatch directly on the client with typed route names and results
const result = await api.dispatch<Order>("shop:orders:order:get", {
  arguments: { order_id: "42" },
})
```

For fully typed service wrappers, generate an SDK with `hestia generate sdk`
(after `hestia generate modules` or `hestia sync`). This emits a single
self-contained TypeScript file containing schema-derived request/response
types, `APP_ROUTES`, `APP_OPERATIONS`, and a `createAppSdk(client)` factory
built on `dispatch`. Configure the destination in `hestia.json` with
`"sdk": { "out": "web/src/generated/sdk.gen.ts" }` (or the string shorthand
`"sdk": "web/src/generated/sdk.gen.ts"`); unset defaults to `sdk.gen.ts` and
`--out` overrides it. Pass `--format json` to emit the canonical operation
manifest instead. `blob`, `stream`, `raw`, and `unknown` result operations are
emitted in `APP_ROUTES`/`APP_OPERATIONS` but skipped as typed wrappers (with a
warning); call them directly with `api.dispatch`.

```ts
import { HestiaClient, HttpTransport, type RouteName } from "@asaidimu/hestia"
import { APP_ROUTES, createAppSdk, type AppRouteName } from "./sdk.gen"

const transport = new HttpTransport<RouteName | AppRouteName>(
  "http://localhost:8090",
  "/api",
  undefined,
  undefined,
  APP_ROUTES,
)
const api = new HestiaClient<RouteName | AppRouteName>({
  baseUrl: "http://localhost:8090",
  transport,
})
const sdk = createAppSdk(api)

const order = await sdk.shop.orders.order.get({ order_id: "42" })
```

`generate sdk` is separate from `generate routes` and `hestia sync`: routes
remain the minimal route table, and sync never boots the app to regenerate SDK
artifacts.

### Setup API

```go
// Build the application: load config, migrate, hydrate features, build interfaces.
func Setup(cfg SetupConfig) (*Application, error)

// Application methods:
app.Persistence()   base.Persistence
app.Dispatcher()    abstract.Dispatcher
app.SystemModule()  SystemModule
app.Registrations() []abstract.MessageRegistration
app.RegisterModules(m ...Module) error
app.NewHTTPInterface(cfg http.Config) runtime.Interface
app.NewCLIInterface(cfg cli.Config) runtime.Interface
app.Start() error
app.Shutdown(ctx context.Context) error
app.Close()
```

### CLI Tool

```bash
hestia init                          # scaffold a new project
hestia init <module-path> --library  # scaffold a reusable-module library (pkg/ layout, no app)
hestia add cmd <name>                # new server binary (command entry point)
hestia add module <name>             # scaffold a core module (loaded by every command)
hestia add module <name> --cmd <cmd> # scaffold an opt-in module attached to one command
hestia add service <module> <service> [--entity E] [--no-model]   # scaffold a service (starter ping handler + model)
hestia add model <module> <service> <name> [--entity E]           # create a schema + its generated Go model
hestia add model <module> <name>     # ...or let the service be inferred (single-service module)
hestia use <cmd> <module...>         # add an opt-in module to a command
hestia unuse <cmd> <module...>       # remove an opt-in module from a command
hestia remove module <name>          # remove a module
hestia remove service <module> <service>       # remove a service
hestia remove model <module> <service> <name>  # remove a model
hestia generate modules              # generate internal/autogen/modules.go
hestia generate service <module> <service>     # regenerate registrations.go/policies.go for one service
hestia generate services             # regenerate every service
hestia generate routes [--out FILE] [--const NAME] [--format ts|json] [--command CMD] [--only-custom] [--exclude-prefix P]
hestia generate sdk [--out FILE] [--format ts|json] [--command CMD] [--only-custom] [--exclude-prefix P]
hestia migrate [module] [--check|--dry-run]  # normalize + generate per-module migrations
hestia migrate squash <collection> --module=<module>
hestia sync                          # migrate all modules, codegen, wire services, module registry
```

The old noun-first spellings (`hestia service new`, `hestia service generate`, `hestia model new <name> --module=X`) still work through the transition — they print a deprecation warning and forward to the verb-first forms above.

**Module libraries:** `hestia init <module-path> --library` scaffolds a repository of reusable modules instead of an application — a `pkg/` layout (one directory per module, each with a generated README and package doc), per-module migrations, and a Makefile with `test`/`sync`/`check`, but no entry point or commands. Consumers import the module packages and wire them via `SetupConfig.Modules` (each module's migrations apply at the consumer's boot through `Module.Migrate`); the library keeps its own generated code and migrations current with the same `hestia sync` loop.

---

## Project Architecture

### Core Concepts

#### Message

Every operation in hestia is a named message — a colon-delimited quadruple:

```
module:feature:scope:action
```

HTTP routes, CLI commands, permission scopes, and SDK method names are mechanically derived from this name. No manual route registration.

| Message | HTTP |
|---|---|
| `system:auth:session:create` | `POST /api/system/auth/session/create` |
| `system:users:user:get` | `GET /api/system/users/user/get/{user_id}` |
| `system:collections:document:get` | `GET /api/system/collections/document/get/{name}/{doc_id}` |

#### Dispatcher Chain

Every message passes through a chain of middleware before reaching the handler:

```
HTTP ─▶ fasthttp transport ─▶ auth middleware ─▶ route closure ─▶ Dispatcher Chain ─▶ handler
                                                                │
                          ┌─────────────────────────────────────┴──────────────────────────┐
                          │ bootstrap → secure → ratelimit → throttle                       │
                          │ → tenant → blob → recovery → audit                              │
                          │ → LocalDispatcher                                               │
                          └─────────────────────────────────────────────────────────────────┘
```

#### Module

A module is a bundle of services and owns its migrations. During boot every module's `Migrate` runs in dependency order before any module's `Setup`; then `Setup` registers its service providers into the shared runtime container, the container is sealed, and `Capabilities` collects message registrations.

```
core/<module>/ or modules/<module>/
├── module.go          // Module: Name(), Migrate(p), Setup(rt), Capabilities(rt)
├── migrations/        // module-owned migrations (generated by hestia migrate/sync)
│   ├── schemas.lock.json
│   ├── registry.go
│   └── <uuid>__<collection>__<bump>.go
└── <service>/
    ├── service.go     // service struct + constructor
    ├── handler.go     // @hestia.register service methods
    ├── registrations.go / policies.go  // generated
    └── model/
        ├── <entity>.schema.json        // source of truth
        └── <entity>.model.go           // generated model
```

### Built-in Features

| Feature | Message scope | Purpose |
|---|---|---|
| auth | `system:auth:*` | Sessions, JWT tokens, password auth, bootstrap |
| users | `system:users:*` | User CRUD + registration |
| apikeys | `system:apikeys:*` | API key management with rotation |
| policies | `system:policies:*` | CEL-based operation policies, rate limits, throttling |
| blobs | `system:blobs:*` | Namespaced file storage (incl. resumable uploads) |
| collections | `system:collections:*` | Schema-less document CRUD |
| operations | `system:operations:*` | Operation metadata & policy bindings |
| audit | `system:audit:*` | Access + audit logging |
| notifications | `system:notifications:*` | Mailer-backed notifications |
| schedules | `system:schedules:*` | Cron-based scheduling |
| settings | `system:settings:*` | Runtime settings |
| tenants | `system:tenants:*` | Multi-tenant isolation |

### Persistence

hestia uses **[go-anansi/v8](https://github.com/asaidimu/go-anansi)** as its document store. Schemas are declared as plain `.schema.json` files, and models/DTOs are generated from them.

The default backend is **SQLite** (via `mattn/go-sqlite3`, WAL mode), embedded in-process. A **Pebble-backed event bus** powers change notifications.

#### Schema Workflow

1. Create a schema with `hestia add model <module> <service> <name>` or edit `<service>/model/*.schema.json` (never rename existing IDs)
2. `hestia sync --dry-run` to validate
3. `hestia sync` to migrate every module, regenerate the model structs & DTOs, and re-wire services and the module registry; `hestia migrate <module>` migrates one module
4. In CI, `hestia sync --check` fails when any module's migrations are out of date

Each module owns its migrations under `<module>/migrations/` with its own
`schemas.lock.json` and generated `registry.go`. A module-scoped project gets a
generated `module.go` whose `Migrate` calls its module migrations package, so
`hestia.Setup` applies only the modules a command actually loads — an unused
opt-in module is never imported by that command's registry and creates no
collections.

anansi's codegen and agent tooling is built in, so there is no second tool to
install: `hestia codegen golang` and `hestia agents` are anansi's commands,
while `hestia add model` and `hestia migrate` replace anansi's `schema` and
`migrate` with module-aware versions. Run them from the project root. Settings
come from `hestia.json` (including the client route-table output via
`routes.out`); an optional `anansi.json` can set generator options
but cannot override schema glob, lockfile or migrations paths in module-scoped
projects. Legacy projects (`modules` list or explicit `anansi.json` schema
paths) keep the project-wide anansi layout.

Module-scoped modules implement `Migrate` for you:

```go
func (m Module) Migrate(ctx context.Context, p base.Persistence) error {
    return migrations.Apply(ctx, p) // the module's migrations package
}
```

`SetupConfig.Migrate` remains available as a custom escape hatch after the
system boot.

#### Custom Backend

The persistence layer is database-agnostic. Everything goes through `query.DatabaseInteractor`:

```go
type DatabaseInteractor interface {
    SchemaManager
    SelectDocuments(ctx, schema, query) ([]map[string]any, int64, error)
    InsertDocuments(ctx, schema, records) ([]map[string]any, error)
    UpdateDocuments(ctx, schema, updates, filters, returning) ([]map[string]any, int64, error)
    DeleteDocuments(ctx, schema, filters, unsafeDelete) (int64, error)
    StartTransaction(ctx) (DatabaseInteractor, error)
    Commit(ctx) error
    Rollback(ctx) error
    // ...
}
```

Plug in Postgres or any other backend via `SetupConfig.PersistenceFactory`.

### Request Lifecycle

1. **Auth middleware** tries: session cookie → API key → anonymous
2. **Route closure** builds `{arguments, modifiers, payload}` from the HTTP request
3. **Dispatcher chain** layers bootstrap gating, authorization, rate limiting, throttling, tenant scoping, blob routing, panic recovery, and audit logging
4. **Handler** executes business logic, returns a `*Result` with a `Kind` discriminant
5. **Serializer** converts the result to an HTTP response

### Bootstrap

1. **First run** — no admin seed exists. Creates an admin user with random credentials, generates an ephemeral API key.
2. **Only bootstrap-safe routes** are exposed: `system:auth:session:create` and `system:auth:bootstrap:password:set`.
3. User sets the admin password via the CLI (`hestia --bootstrap`), the client SDK, or directly.
4. **On restart** — the stored password hash seed is compared to the current hash. If they differ, `bootstrapped = true`.
5. All routes become available.

---

## Writing a Module

### Project Structure

```
module/<name>/
├── module.go          // Module: Name(), Setup(rt), Capabilities(rt)
└── <feature>/
    ├── feature.go     // Register(rt) + Registrations(rt) → []MessageRegistration
    ├── handler.go     // service methods (annotate with @hestia.register)
    └── model.go       // store + input/output types
```

### Module Interface

```go
type Module interface {
    Name() string
    Setup(ctx context.Context, rt abstract.Container) error
    Capabilities(rt abstract.Container) ([]Capability, error)
    Dependencies() []string
    Start(ctx context.Context) error
    Stop(ctx context.Context) error
    Health(ctx context.Context) any
}
```

### Example Module

```go
type Module struct {
    module.BaseModule
}

func New() *Module { return &Module{} }

func (m *Module) Name() string { return "mymodule" }

func (m *Module) Setup(ctx context.Context, rt abstract.Container) error {
    return greeter.Register(rt)
}

func (m *Module) Capabilities(rt abstract.Container) ([]abstract.Capability, error) {
    regs, err := greeter.Registrations(rt)
    if err != nil {
        return nil, err
    }
    return []abstract.Capability{{Name: "mymodule", Messages: regs}}, nil
}
```

### Registration

```go
func Register(rt abstract.Container) error {
    return abstract.Register[*GreeterService](rt, func(c abstract.Container) (*GreeterService, error) {
        return NewGreeterService(c)
    })
}

func Registrations(rt abstract.Container) ([]abstract.MessageRegistration, error) {
    s := abstract.MustResolve[*GreeterService](rt)
    return []abstract.MessageRegistration{
        {Name: "mymodule:greeter:hello:create", Handler: dispatch.HandleDocument[HelloInput, *Greeting](s.Hello), Intent: abstract.Create},
    }, nil
}
```

### Wiring Into the Application

```go
app, err := hestia.Setup(hestia.SetupConfig{
    Modules: []hestia.Module{mymodule.New()},
})
```

---

## Development & Contributing

### Available Scripts

- `make build` — Build the CLI tool
- `make test` — Run all Go tests
- `make test-server` — Build the auto-reloading test server
- `make test-client` — Run TypeScript client tests

### Testing & Quality Standard

```bash
make test
```

### Test Server

A live, auto-reloading test server runs at `./cmd/test-server` on port **8070**.

```sh
lsof -ti :8070 | xargs kill   # stop the old process
go build -o test-server ./cmd/test-server
./test-server &
```

Default credentials: `admin@test.local` / `password123`

### Contributing Guidelines

1. Fork the project repository.
2. Create a feature branch (`git checkout -b feature/amazing-feature`).
3. Commit changes (`git commit -m 'feat: add amazing feature'`).
4. Push to branch (`git push origin feature/amazing-feature`).
5. Open a Pull Request.

---

## Troubleshooting & FAQ

### Troubleshooting

- **CGo build fails**: Ensure a C compiler is installed (`gcc` on Linux, `xcode-select --install` on macOS).
- **Port already in use**: Change the `PORT` environment variable or use `SetupConfig` to set a different port.
- **Auth fails on first request**: The system bootstraps on first run. Use the ephemeral API key from startup logs, or set `FORCE_BOOTSTRAPPED=true` for development.

### FAQ

- **Q**: Is hestia a web framework?
  **A**: No. hestia is an application kernel — a Go library you embed. It provides persistence, auth, policies, and other services as primitives. You choose how to expose them (HTTP, CLI, desktop, etc.).

- **Q**: Can I use Postgres instead of SQLite?
  **A**: Yes. The persistence layer is database-agnostic. Implement `query.DatabaseInteractor` and pass it via `SetupConfig.PersistenceFactory`.

- **Q**: How do I add custom authentication?
  **A**: hestia's auth is built-in but extensible. You can add middleware to the dispatcher chain via `SetupConfig.DispatcherChainFunc` or implement a custom `CredentialsProvider`.

- **Q**: Does it work on mobile or IoT?
  **A**: Yes. hestia embeds SQLite and runs in-process. It has no external service dependencies, making it suitable for edge, mobile, and IoT deployments.

---

## License

Distributed under the MIT License. See `LICENSE.md` for more information.

## Acknowledgments

- **[go-anansi/v8](https://github.com/asaidimu/go-anansi)** — schema-driven document store, migrations, codegen
- **[go-iam/v2](https://github.com/asaidimu/go-iam)** — access control (CEL-based rules)
- **[go-events/v2](https://github.com/asaidimu/go-events)** — event bus (Pebble-backed)
- **[go-sqlite3](https://github.com/mattn/go-sqlite3)** — embedded SQLite
- **[fasthttp](https://github.com/valyala/fasthttp)** — HTTP transport
- **[cel-go](https://github.com/google/cel-go)** — CEL policy evaluation
- **[go-cron](https://github.com/netresearch/go-cron)** — scheduler
- **[go-mail](https://github.com/wneessen/go-mail)** — SMTP notifications
- **[wails/v3](https://github.com/wailsapp/wails)** — desktop bindings
- **[zap](https://github.com/uber-go/zap)** — structured logging
- **[cobra](https://github.com/spf13/cobra)** — CLI framework
