# Active Session Tracking (closes unlimited concurrent sessions gap)

**Status:** implemented end-to-end (schema + store + DI + APIs + policies + tests)  
**Created:** 2026-12-01  
**Updated:** 2026-12-02  
**Goal:** ERP-grade session management: tracked concurrent sessions, selective revocation, concurrent limits.

## Problem

Sessions were pure HMAC-signed tokens with only a negative blocklist. One user
could create unlimited concurrent sessions; there was no list or selective
revoke (only current-token logout or nuclear `TokenVersion` bump).

## Solution (hybrid)

Keep the signed token as the fast-path credential. Add a **positive session
store** (`SessionStore`) that records every issued session.

### Files

| Path | Role |
|------|------|
| `core/system/auth/model/sessions.schema.json` | Anansi **authoring-form** schema for `_sessions_` (name keys; no hand `_id_`/`_metadata_`) |
| `core/system/auth/session_store.go` | `SessionStore` interface + `MemorySessionStore` |
| `core/system/auth/credential_provider.go` | Create/Validate/Refresh + `WithSessionStore` / `WithMaxConcurrentSessions` |
| `core/system/auth/service.go` | `ListSessions`, `RevokeSession`, `RevokeOtherSessions`; logout marks store |
| `core/system/auth/registrations.go` | `session:list`, `session:revoke`, `session:revoke_others` |
| `core/system/auth/policies.go` | Bindings → `authenticated` |
| `core/system/auth/model/inputs.go` / `outputs.go` | DTOs |
| `core/system/module.go` + `provider.go` | DI: create store, wire into CredProv, register `SessionStore` |
| `core/runtime/config.go` + `core/hestia.go` | `MaxConcurrentSessions` / `MAX_CONCURRENT_SESSIONS` |
| `core/system/auth/session_*_test.go` | Unit + behavioural tests |

### Behaviour

1. **CreateSession** — enforce max concurrent (FIFO eviction) → mint token → insert store row (fail closed on store error).
2. **ValidateSession** — signature / expiry / blocklist + reject if store-revoked; touch `last_seen_at`.
3. **RefreshSession** — rotate SID, revoke old store row, create new row.
4. **Delete / Revoke / Revoke others** — store + blocklist.
5. **ListSessions** — active sessions for caller with `current` flag.

### Config

| Source | Key |
|--------|-----|
| SetupConfig / Config | `MaxConcurrentSessions` (0 = unlimited) |
| Env | `MAX_CONCURRENT_SESSIONS` |

### Anansi follow-up (persistence-backed store)

Schema is authoring-form. From repo root:

```bash
anansi migrate generate --dry-run
anansi migrate generate
anansi codegen golang
git diff --stat
```

Then replace `MemorySessionStore` with a `TokenBlocklist`-style persistence
wrapper over the generated `SystemSessions` model.

### Tests

```bash
go test ./core/system/auth/ \
  -run 'SessionStore|Tracking|Concurrent|RefreshSession_Rotates|ValidateSession_Rejects|Unlimited'
```

### Remaining optional hardening

- [ ] Persistence-backed `SessionStore` after codegen
- [ ] Capture IP / User-Agent at create from transport context
- [ ] Admin list/revoke variants
- [ ] Idle timeout on `last_seen_at`
