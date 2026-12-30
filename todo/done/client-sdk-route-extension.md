# Client SDK route-table extension

## Context

DevNotes `#pfdc4p` (issue) and `#rt8e2m` (todo) recorded that downstream
projects could not feed routes registered by their own modules into the
TypeScript client. `HttpTransport` looked up every dispatch/URL in the
generated core `ROUTE_TABLE`, and the only route-table generator was
`cmd/gen-routes`, hard-wired to hestia's own repository and `ROUTE_TABLE` name.
Both notes are now resolved.

## Decisions

- `HttpTransport` takes an optional fifth constructor argument `extraRoutes`
  merged over the built-in `ROUTE_TABLE`; any key colliding with a built-in
  route fails fast with `ROUTE_TABLE_COLLISION` rather than silently shadowing
  a core route.
- Route-table derivation and rendering live in `core/runtime/route`, shared by
  hestia's own `cmd/gen-routes` and the CLI. `RouteDoc` and `RouteTable` are
  exported from the client package root, along with `ROUTE_TABLE` and
  `RouteName`.
- `hestia generate routes` emits extension routes only by default
  (`--only-custom` defaults to true, excluding `system:*`), writes
  `routes.gen.ts` with `APP_ROUTES` / `AppRouteName` by default, and accepts
  `--out`, `--const`, `--format ts|json`, `--command`, `--only-custom` and
  repeatable `--exclude-prefix`.
- The CLI boots the project's generated `internal/autogen/modules.go` registry
  against in-memory SQLite via a temporary `go run` bootstrap in a hidden
  directory under the project root. Route metadata is staged through a temp
  JSON file so application logs/banner cannot corrupt it.
- `hestia sync` was not changed to run route generation automatically: booting
  a project on every sync would add significant cost and side effects. The
  default output location is configurable in `hestia.json` (`routes.out`, or
  `routes` as a path string); `hestia generate routes --out` overrides it and
  unset defaults to `routes.gen.ts`.

## Tasks

- [*] Add `RouteDoc`, `RouteTable`, and `extraRoutes` support to
  `client/packages/core/core/client.ts`; use the per-instance table in
  `dispatch()` and `routeUrl()`; fail fast on built-in collisions; export route
  types/table from `client/packages/core/index.ts`.
- [*] Add client tests for extension dispatch, URL resolution, missing routes,
  and collision errors (`client/packages/core/core/routes.test.ts`).
- [*] Extract `BuildTable`, `TableOptions`, `RenderTypeScript`, and
  `RenderJSON` into `core/runtime/route/table.go`, with unit tests; slim
  `cmd/gen-routes/main.go` to call the shared helper and preserve byte-identical
  `routes.gen.ts`.
- [*] Add `hestia generate routes` in `cmd/hestia/core/routes.go`, including the
  bootstrap template, command-registry resolution (`--command` for multiple
  commands, legacy `Modules()` fallback), formatting/filtering, and JSON/TS
  outputs; add end-to-end and flag/command-selection tests in
  `cmd/hestia/core/routes_test.go`.
- [*] Update `README.md` and `skills/SKILL.md` with the CLI command and
  `HttpTransport` extension usage.
- [*] Resolve DevNotes `#pfdc4p` and `#rt8e2m`.

## Verification

- `go test ./core/runtime/route/ ./cmd/hestia/core/...` passes (including a
  downstream temp-project test that runs `hestia generate routes` and checks
  TS + JSON outputs).
- `go generate ./cmd/gen-routes` leaves
  `client/packages/core/core/routes.gen.ts` unchanged (122 routes).
- `cd client && bunx vitest --run packages/core/core/routes.test.ts` passes
  (125 tests), and `cd client/packages/core && bunx tsc --noEmit -p
  tsconfig.json` passes.
