# @asaidimu/hestia

TypeScript client SDK for the [Hestia](https://github.com/asaidimu/hestia) platform — a lightweight, modular backend framework.

## Features

- **Auth** — login, register, refresh, logout, session management with auto-refresh on 401
- **Collections** — generic CRUD over any named collection via `HestiaCollection<T>`
- **Data Views** — read-only handles over stored server queries via `HestiaDataView<T>` (create with `{ name, query, materialized }`, query, refresh materialized snapshots)
- **Documents** — every returned document carries `id()` and `metadata()` envelope accessors (payload fields are untouched; serialisation is unaffected)
- **API Keys** — create, list, get, update, rotate, delete API keys
- **Policies** — manage policy operations, rules, validation, and reload
- **Audit Logs** — query and filter audit entries
- **Blobs** — upload, download, list, and manage blob storage namespaces
- **Capabilities** — query available capabilities
- **Reactive Paging** — observable paginated data with resize/navigate/subscribe
- **Offline-first sync** — local outbox + watermark pull backed by `@asaidimu/utils-database`

## Installation

```bash
npm install @asaidimu/hestia
# or
bun add @asaidimu/hestia
```

## Quick Start

```ts
import { HestiaClient, WailsTransport } from "@asaidimu/hestia"

// HTTP mode (browser/node)
const api = new HestiaClient({ baseUrl: "http://localhost:8070" })

// Wails v3 desktop mode — pass the generated service binding. Wails v3 has no
// window.go/window.runtime globals and serves the frontend and /api from the
// same origin, so relative URLs work on every platform.
import * as HestiaService from "./bindings/github.com/asaidimu/hestia/utils/wails/v3service.js"

const desktop = new HestiaClient({
  baseUrl: "", // relative HTTP paths (wails://localhost / http://wails.localhost)
  transport: new WailsTransport({
    bindings: {
      Dispatch: (req) => HestiaService.Dispatch(req as any) as any,
    },
    baseUrl: "",
  }),
})
// Now desktop.auth.login(), desktop.users.find(), etc. call Go directly

// Login as admin
const { token, user } = await api.auth.login("admin@test.local", "password123")
console.log("Logged in as", user.email)

// List users
const { data: users } = await api.users.find()
console.log(`Found ${users.length} users`)

// Create an API key
const key = await api.keys.create({ name: "CI/CD Deploy Key" })
console.log("API key:", key.key)

// Reactive pager
const pager = api.users.page()
pager.subscribe((page) => console.log("Page:", page.page.number))
await pager.resize(25, 1)
```

### Graceful shutdown

In Node, call `close()` before the process exits. It stops the auto-heartbeat
timer, closes the cross-tab auth channel, aborts open streams and flushes/closes
the persistence adapter. It is safe to call more than once.

```ts
const api = new HestiaClient({ baseUrl: "http://localhost:8070" })
// ... work ...
await api.close()
```

## API

### `HestiaClient`

The main entry point. Construct with a `baseUrl` pointing to a Hestia server.

| Property | Type | Description |
|---|---|---|
| `auth` | `HestiaAuth` | Authentication (login, register, refresh, logout) |
| `users` | `HestiaUsers` | User management |
| `keys` | `HestiaKeyStore` | API key management |
| `policies` | `HestiaPolicies` | Policy operations and rules |
| `auditLogs` | `HestiaAuditLogs` | Audit trail queries |
| `appLogs` | `HestiaAppLogs` | Application runtime log queries |
| `collections` | `HestiaCollections` | Generic collection metadata |
| `blobs` | `HestiaBlobClient` | Blob (file) storage |
| `capabilities` | `HestiaCapabilities` | Available capabilities |
| `client` | `Transport` | Low-level transport (HTTP or Wails) |

### Auth

```ts
// Login — stores tokens and identity in the reactive store
const result = await api.auth.login(email, password)

// Register a new user (requires admin session)
const user = await api.auth.register(email, password, name)

// Refresh tokens
const pair = await api.auth.refresh(refreshToken)

// Logout — clears stored tokens
await api.auth.logout()

// Health check (public endpoint, no auth required)
const health = await api.auth.health()
```

### Collections

```ts
// Get a typed collection handle
const docs = api.collection<MyType>("my_collection")

// CRUD operations
const list = await docs.find(query?)
const item = await docs.read(id)
const created = await docs.create(document)
const updated = await docs.update(id, partial)
await docs.delete(id)
```

### Offline-first sync

A granular, Anansi-compatible local store (`DatabaseSyncLocalStore`) keeps
documents, the pending outbox, pull cursors, and tombstones as separate records
in `@asaidimu/utils-database` collections. `SyncEngine` writes locally first,
pushes the outbox, then pulls by `_metadata_.updated` / `_id_` watermark.

```ts
import {
  DatabaseConnection,
  createIndexedDbStore,
} from "@asaidimu/utils-database"
import {
  DatabaseSyncLocalStore,
  HestiaCollectionRemote,
  SyncEngine,
} from "@asaidimu/hestia"

const db = await DatabaseConnection(
  { database: "hestia-sync" },
  (config) => createIndexedDbStore(config),
)
const local = await DatabaseSyncLocalStore.open(db)
const sync = new SyncEngine(local, new HestiaCollectionRemote(api.client), {
  conflictStrategy: "server-wins",
})
sync.track("my_collection")

await sync.pull() // hydrate from the server
await sync.create("my_collection", { title: "works offline" })
await sync.syncOnce() // push outbox, then pull again

const docs = await local.listLocal("my_collection")
```

Server-assigned IDs are reconciled after create pushes. Hestia's generic
update/delete routes do not enforce `expectedVersion`, so the engine does a
best-effort read-compare when a base version is known; remote deletes are not
propagated by the watermark pull.

### Reactive Paging

```ts
const pager = api.users.page()

// Subscribe to page changes
const unsub = pager.subscribe((page) => render(page.data))

// Navigate, resize, sort, filter
await pager.navigate(2)
await pager.resize(50, 1)
await pager.sort({ field: "email", order: "asc" })
await pager.filter({ email: { $like: "%@example.com" } })

// Manual refresh
await pager.refresh()

// Cleanup
unsub()
```

### Auto-Refresh

The client transparently refreshes expired JWT access tokens on 401 responses. Concurrent requests that receive 401 are deduplicated — only one refresh call is made. API-key requests (with `X-API-Key` header) are excluded from auto-refresh.


## Development

```bash
# Install dependencies
bun install

# Run tests (requires a running test-server on :8070)
./test-server &
bun test
```

## License

MIT
