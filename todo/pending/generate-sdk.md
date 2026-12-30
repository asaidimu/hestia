# Typed SDK generation (`hestia generate sdk`)

## Context

Downstream modules already expose typed message contracts through
`@hestia.register`: message name (`module:feature:scope:action`), intent,
description, input schema (including nested `arguments`, `payload`,
`modifiers`, and `context` sections produced by `SchemaFromTypeWithTag`), output
schema, and annotations-derived result shape. `hestia generate routes` only
emits route dispatch metadata (`method`, `route`, `arguments`) for
`HttpTransport` extension routes.

A dedicated `hestia generate sdk` command is preferred over overloading
`generate routes`: routes remain the minimal route table, while the SDK
generator emits typed request/response models, an operation manifest, and a
generated service factory built on `HestiaClient.dispatch`. Core SDK remains
hand-written; generated SDK output is extension-only by default.

## Target UX

- Config in `hestia.json`: `"sdk": "web/src/generated/sdk.gen.ts"` or
  `"sdk": { "out": "web/src/generated/sdk.gen.ts" }`; default `sdk.gen.ts`.
- CLI: `hestia generate sdk [--out FILE] [--format ts|json] [--command CMD]
  [--only-custom] [--exclude-prefix P]`. `--out` overrides config, and
  command/filter semantics match `hestia generate routes`.
- Generated single self-contained TypeScript file:
  - `APP_ROUTES` / `AppRouteName` route table (same shape as route generator).
  - Schema-derived TypeScript interfaces for input/output DTOs.
  - `APP_OPERATIONS` / `AppOperationName` typed operation map.
  - `createAppSdk(client)` returning nested service namespaces, e.g.
    `sdk.shop.orders.order.get({ order_id: "42" })`.
  - Generated file imports only types (`DispatchInput`, `HestiaResponse`) from
    `@asaidimu/hestia`; the client parameter is structurally typed as
    `{ dispatch(name, input) }` so it works with `HestiaClient` and test mocks.
- JSON format emits the canonical manifest (routes, operations, schemas,
  result kinds) for debugging and future non-TS generators.

```ts
const transport = new HttpTransport<RouteName | AppRouteName>(
  baseUrl, "/api", undefined, undefined, APP_ROUTES,
)
const api = new HestiaClient<RouteName | AppRouteName>({ baseUrl, transport })
const sdk = createAppSdk(api)

const order = await sdk.shop.orders.order.get({ order_id: "42" })
```

## Required runtime metadata

Current `MessageRegistration` has `Input.Schema`, `Output`, flags, and handler,
but no explicit wire response kind. The HTTP serializer writes
`{ data: <result payload>, metadata: {...} }` and chooses the payload field
from the concrete `Result`, so output typing cannot be inferred reliably from
`Output` alone.

1. Add an explicit result kind to `abstract.MessageRegistration` (e.g.
   `ResultKind` string enum: `empty`, `document`, `documents`, `page`, `blob`,
   `stream`, `raw`, `unknown`). Populate it in generated registrations from
   `annotate.Annotation.Result`; keep zero/unknown backward-compatible for
   hand-written registrations.
2. Extend annotation/generator coverage for page results and explicit output
   types on raw handlers. For blob/stream/raw operations without a declared
   output type, mark the result as opaque/unknown instead of guessing.
3. Add shared operation-manifest building under a runtime package (e.g.
   `core/runtime/sdk` or `core/runtime/api`) with a helper to extract section
   schemas (`arguments`, `payload`, `modifiers`, `context`) from
   `abstract.Input.Schema`. Include full JSON schemas for input and output,
   flags (`FireAndForget`, `Streaming`, `Internal`), intent, description, and
   the derived `RouteDoc`. Reuse filtering semantics from `core/runtime/route`.
4. This metadata layer should be transport-neutral and unit-tested; it must not
   change existing dispatch or serialization behavior.

## CLI and generator plan

1. Extract the temporary `go run` registry bootstrap used by
   `cmd/hestia/core/routes.go` into a shared helper, then add
   `cmd/hestia/core/sdk.go`.
2. Add `SDK *SDKConfig` (string or `{ out }`) to `hestia.json`, preserving
   omission on config rewrites like `RouteConfig`.
3. Bootstrap the project's generated module registry against in-memory SQLite,
   collect `app.Registrations()`, build the filtered manifest, and write either
   TypeScript or JSON output. Fail loudly on:
   - invalid `--format`,
   - missing generated modules registry,
   - unresolvable type-name collisions,
   - malformed command selection.
4. TypeScript schema conversion:
   - deterministic recursive `definition.Schema` -> TS conversion;
   - required/optional/nullable fields, arrays, records, enums (literal unions),
     objects/references, unused unions -> `unknown` with warning;
   - split each operation's input into `Args`, `Payload`, and `Modifiers` types
     (omit empty sections); do not expose `context` as body input;
   - emit shared nested DTO interfaces by schema name, deduplicating identical
     schemas and deterministically suffixing collisions;
   - sort all output by message name / schema ID for stable diffs.
5. Operation map and service factory:
   - parse `module:feature:scope:action` into camelCase nested namespaces,
     falling back to `sdk.operations[messageName]` for non-standard names;
   - detect and fail on service-path collisions;
   - build `DispatchInput` from ergonomic arguments (`arguments`, `payload`,
     `modifiers`, optional request options such as `headers`/`signal`);
   - unwrap the server envelope in generated wrappers:
     - `document` -> `Promise<T>`
     - `documents` -> `Promise<T[]>`
     - `page` -> `Promise<{ data: T[]; page?: PaginationInfo }>`
     - `empty` -> `Promise<void>`
     - `blob`/`stream`/`raw`/`unknown` -> not generated as typed wrappers in the
       first pass (emit a warning and leave the route available through raw
       `api.dispatch`); revisit once streaming/blob helpers are standardized.
6. Keep `hestia sync` unchanged (it must not boot the app just to generate SDK
   artifacts). Document that `generate sdk` requires generated modules from
   `hestia generate modules` and runs the same temporary Go bootstrap as route
   generation.

## Implementation phases

- [*] Add explicit result-kind metadata to `abstract.MessageRegistration`,
  annotation/codegen propagation, and shared schema-section/manifest helpers in
  `core/runtime/sdk` (or equivalent) with Go unit tests.
- [*] Add `sdk` config parsing and `hestia generate sdk` skeleton with shared
  registry bootstrap and `--format json` manifest output; test config/CLI
  selection and failures.
- [*] Implement deterministic schema-to-TypeScript conversion, `APP_OPERATIONS`,
  `APP_ROUTES`, and collision handling with golden tests.
- [*] Implement `createAppSdk` service factory, envelope unwrapping, and
  generated-client tests against a mock transport.
- [*] Add an end-to-end temp-project CLI test covering `hestia generate
  modules` -> `hestia generate sdk`; verify TypeScript output compiles with
  `tsc` and JSON manifest is stable.
- [*] Update `README.md`, `skills/SKILL.md`, and command docs; add follow-up
  notes for blob/stream/raw typed operations if deferred.

## Open questions to resolve during implementation

- Should `module:feature:scope:action` maps use the exact TS service nesting
  (`sdk.shop.orders.order.get`) or collapse scope/feature when names repeat?
  Recommend exact four-segment nesting with collision errors.
- Should operation metadata expose `Output` schema on `documents` as the element
  type or the wire array type? Recommend storing element schema in the manifest
  with `result_kind` describing the array/envelope transformation.
- Whether to add runtime validation from embedded schemas to generated SDK
  wrappers later; keep initial SDK lean and rely on server validation.

## Implementation status

Core implementation is complete: result-kind metadata propagation,
canonical manifest/schema normalization (`core/runtime/sdk/schema.go`,
`manifest.go`), deterministic TypeScript rendering with `createAppSdk` and
collision checks (`core/runtime/sdk/typescript.go`), shared registry bootstrap,
`hestia generate sdk` CLI/config integration, and e2e tests covering `tsc` and
mock-client runtime behavior.

### Deferred follow-ups

- Typed wrappers for `blob`, `stream`, and `raw` operations. They currently
  appear in `APP_ROUTES`/`APP_OPERATIONS` with a warning and must be called via
  `client.dispatch` until streaming/blob helpers are standardized.
- Add runtime schema validation in generated wrappers if server validation
  proves insufficient; the initial SDK relies on server-side validation.
- Revisit `page` response metadata typing if pagination fields change beyond
  `{ number, size, count, total, pages }`.
