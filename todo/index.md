# TODO index

Entry point for tracked work. Update this file whenever a document moves
between folders.

## Current focus

- No single focus; see the active workstreams below.

## Workstreams

| Status | Document | Summary |
|---|---|---|
| active | [active/cli-nomenclature.md](active/cli-nomenclature.md) | CLI nomenclature: verb-first add/generate grammar with deprecation shims. |
| active | [active/library-init.md](active/library-init.md) | `hestia init --library`: pkg-layout reusable-module repositories. |
| active | [active/async_dispatcher_refactor.md](active/async_dispatcher_refactor.md) | Async dispatcher refactor follow-ups. |
| active | [active/HandlerGenerics.md](active/HandlerGenerics.md) | Handler generics work. |
| active | [active/scheduler-system-schedules.md](active/scheduler-system-schedules.md) | Scheduler/system schedules work. |
| active | [active/secure-workflow-runtime.md](active/secure-workflow-runtime.md) | Secure workflow runtime. |
| active | [active/streaming-codegen.md](active/streaming-codegen.md) | Streaming codegen. |
| pending | [pending/audit-reliability.md](pending/audit-reliability.md) | Audit durability/observability gaps. |
| pending | [pending/authz-cache-management.md](pending/authz-cache-management.md) | Authz cache management. |
| pending | [pending/blob-service-hardening.md](pending/blob-service-hardening.md) | Remaining blob hardening follow-ups. |
| pending | [pending/codegen-v2-dtos.md](pending/codegen-v2-dtos.md) | Codegen v2 DTOs. |
| pending | [pending/cross-cutting-concerns.md](pending/cross-cutting-concerns.md) | Cross-cutting concerns. |
| pending | [pending/generate-sdk.md](pending/generate-sdk.md) | `hestia generate sdk` core implemented; deferred typed blob/stream/raw wrappers. |
| pending | [pending/notification-delivery-generalization.md](pending/notification-delivery-generalization.md) | Generalize notification delivery as addressable sink routing (inbox vs delivery) and expose delivery as a Hestia message. |
| pending | [pending/notifications_security_check.md](pending/notifications_security_check.md) | Notification ownership/backpressure/lifecycle security & correctness checks. |
| pending | [pending/hardening.md](pending/hardening.md) | Hardening follow-ups. |
| pending | [pending/integration-system-testing.md](pending/integration-system-testing.md) | Integration/system testing. |
| pending | [pending/migrate_features.md](pending/migrate_features.md) | Feature migration plan. |
| pending | [pending/operations-followups.md](pending/operations-followups.md) | Operations follow-ups. |
| pending | [pending/policy-yaml-rules.md](pending/policy-yaml-rules.md) | Policy YAML rules. |
| pending | [pending/project-structure-review.md](pending/project-structure-review.md) | Project structure review. |
| pending | [pending/resource-registry-and-cleanup.md](pending/resource-registry-and-cleanup.md) | Resource registry/cleanup. |
| pending | [pending/reviews.md](pending/reviews.md) | Reviews. |
| pending | [pending/sequential-id-generation.md](pending/sequential-id-generation.md) | Sequential id generation. |
| pending | [pending/typed-envelopes.md](pending/typed-envelopes.md) | Typed envelopes. |
| pending | [pending/user-impersonation.md](pending/user-impersonation.md) | User impersonation. |
| done | [done/per-actor-rate-limits.md](done/per-actor-rate-limits.md) | Per-actor rate limits/throttles (apikey identity, quota enforcement, identity validation, throttle actor dimension). |
| done | [done/client-sdk-route-extension.md](done/client-sdk-route-extension.md) | Client SDK route-table extension: `HttpTransport` extraRoutes, shared route-table helper, `hestia generate routes`. |
| done | [done/module-scoped-migrations.md](done/module-scoped-migrations.md) | Module-scoped models and migrations: service `model/`, module `migrations/`, `Module.Migrate`, new CLI surface. |
| done | [done/TODO.md](done/TODO.md) | Earlier completed TODO log. |
| done | [done/cli-module-registry-and-default-core.md](done/cli-module-registry-and-default-core.md) | Single `modules.go` aggregator; `add module` defaults to core, features opt-in. |
| done | [done/hestia-client-sync-integration.md](done/hestia-client-sync-integration.md) | Offline-first client sync backed by `@asaidimu/utils-database`. |
| done | [done/http-required-input-sections.md](done/http-required-input-sections.md) | Fix HTTP required-field validation rejecting flat request bodies mapped into input payload/arguments sections. |
| done | [done/login-dead-session-cookie.md](done/login-dead-session-cookie.md) | Ignore revoked session cookies on credential-entry operations so login is never blocked by a dead cookie. |

## Folders

- `active/` — partially landed or in-progress work.
- `pending/` — planned or not-yet-started work (and open follow-ups).
- `done/` — completed work kept for reference.
