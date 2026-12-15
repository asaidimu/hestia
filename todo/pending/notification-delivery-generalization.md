# Notification delivery generalization (addressable sinks)

**Status:** pending (partially implemented) — core model/router/message wired; follow-ups remain.
**Opened:** 2026-12-15
**Owner:** unassigned
**Related:** `todo/pending/notifications_security_check.md` (open defects: MarkRead ownership, stream backpressure/lifecycle), `todo/active/scheduler-system-schedules.md` (cleanup schedule/report), devnotes `#markread-does-not-enforce-notifi-0ca4e474` and `#notification-stream-silently-dro-c1b50f10` in `core/system/notifications/service.go`.

## Goal

Disambiguate and generalize the notification system by separating **inbox state** from **delivery side effects**, and make delivery an addressable, sink-agnostic Hestia operation.

Current ambiguity:
- `system:notifications:notification:create` (`core/system/notifications/service.go`) creates an **in-app inbox row** only (no template render, no channel fan-out).
- `abstract.Notifier.Send(...)` (`core/runtime/notification/*`) performs **channel delivery** (template render + fan-out). In-app delivery writes `_notifications_` directly (`channel_inapp.go`); email delivery renders/sends SMTP (`channel_email.go`).
- Real external sends bypass the dispatcher and call the notifier directly: password reset (`core/system/auth/service.go`) and update-available (`core/system/updates/service.go`).
- `abstract.Recipient` is destination-coupled (`UserID`, `Email`, `Phone`) and routing is by coarse `ChannelType`, so the core knows about email/phone/user fields instead of addressing destinations generically.

Target model: "internal/external notification" is not the axis. **Inbox** is a queryable domain/store (`system:notifications:notification:*` list/read/stream/count/cleanup). **Delivery** is a side effect routed to addressable sinks; "external" just means a sink whose address is outside Hestia (email/SMS/webhook), while `inbox` is another sink.

## Proposed design

- [*] **Define a generic delivery envelope (address-first).**
  - **Context:** Core should not care about destination kind, only that it can be addressed and routed to a registered sink.
  - **Details:** Introduce a typed scheme key (not raw strings) plus an addressable destination, e.g. `type DeliveryScheme string` / `type Destination struct { Scheme DeliveryScheme; Address string; ... }` / `type Delivery struct { TenantID, To []Destination, Template, Data, Actions, IdempotencyKey }`. Keep the scheme as the sink identity (avoid a parallel type field that can drift). Normalize/validate scheme values (lowercase/non-empty) at registration/send; JSON/wire uses the string-backed type.
  - **Status note:** Implemented as `Notification` / `NotificationDestination` / `DestinationScheme` / `NotificationSink` / `NotificationRouter` / `DeliveryReceipt` in `core/abstract/notification.go`; runtime router in `core/runtime/notification/router.go`.

- [*] **Use typed, extensible, registerable schemes (no hardcoded strings at call sites).**
  - **Context:** Current `ChannelType` constants are the right pattern but only cover built-ins and are coupled to recipient fields.
  - **Details:** Keep built-in constants only for built-in sinks shipped by core (e.g. `SchemeInbox`, `SchemeEmail`; add `SchemeSMS` only when a sink exists). Allow modules to define their own `const SchemeX abstract.DeliveryScheme = "x"` and register a sink without core edits. Registry is the authority: unknown/unregistered scheme returns a structured `common.SystemError` (not `fmt.Errorf`).
  - **Status note:** Built-in `SchemeInbox`/`SchemeEmail` constants; registry accepts any normalized `DestinationScheme`. Unknown scheme returns `ERR_NOTIFICATION_DELIVERY_FAILED` with per-destination receipt.

- [*] **Generalize router/sink interface; register sinks by scheme.**
  - **Context:** Current `Channel`/`Notifier` already has the right seam (`RegisterChannel`/`Send` fan-out).
  - **Details:** Evolve to `Sink`/`Router` (names TBD) with `Scheme()` + `Deliver(ctx, delivery, dest)` (and per-destination receipt/error). `Send` fans out per destination, validates addresses per scheme, and returns per-destination outcomes (important when inbox succeeds but email fails). Copy sink registry state under lock, perform slow external I/O outside the lock (current notifier holds `RLock` across SMTP send). Keep `TemplateResolver` as the render seam.
  - **Status note:** Added `router.go`, `sink_inbox.go`, `sink_email.go`; removed old channel/notifier files. Router snapshots sinks under lock and performs delivery outside lock. Template resolver keyed by `DestinationScheme`.

- [*] **Make notification send a first-class Hestia message (internal service-to-service path).**
  - **Context:** Internal services already have dispatcher/runtime access; producers currently import/call notifier directly.
  - **Status note:** Added `system:notifications:notification:send` (`internal: true`, `rule: root`) via annotated handler + codegen. Uses `model.NotificationSendInput` (with `To []abstract.NotificationDestination`) and returns per-destination receipts. Producers still call router directly; dispatch-based producer path remains open.
  - **Files:** `core/system/notifications/` (new service/handler/registration/policies) or a dedicated delivery feature under the notifications domain; `core/system/provider.go`/module wiring.

- [~] **Migrate producers to dispatch delivery instead of calling notifier directly.**
  - **Context:** Current direct callers: `core/system/auth/service.go` (`PasswordReset` sends email template `password_reset`) and `core/system/updates/service.go` (`notifyAdmins` sends in-app + optional email, with action).
  - **Status note:** Auth reset and updates now call `NotificationRouter.Send` with addressable destinations (email-only / inbox+email). They still call the router directly (not dispatcher message) to avoid bootstrap/DI coupling; migrating to dispatcher send is a follow-up.
  - **Files:** `core/system/auth/service.go`, `core/system/updates/service.go`, related tests.

- [~] **Define inbox-sink semantics and avoid double-writes.**
  - **Context:** In-app channel currently inserts into `_notifications_` directly; `notification:create` also inserts into `_notifications_` (manual/verbatim, no fan-out).
  - **Status note:** Contract documented in code: `notification:create` = verbatim inbox-record write (admin/manual), `notification:send` = template-rendered sink delivery (inbox sink materializes inbox row). Still needs explicit “do not use both for same event” guardrails/tests and possible rename/scope review.
  - **Files:** `core/system/notifications/service.go`, `core/runtime/notification/channel_inapp.go`, docs/README as needed.

- [~] **Fix known notification defects while touching the area.**
  - **Context:** Existing tracked issues overlap this work.
  - **Status note:** MarkRead now scopes update by notification ID + user ID and returns not-found when not owned. Stream now logs dropped events (TrySend/drop count) but still has no replay/cursor and `list` remains hardcoded newest-50/no pagination.
  - **Files:** `core/system/notifications/service.go`, `core/system/notifications/model/system_notifications_utils.go`, `core/runtime/streamsink` usage, client/mock as needed.

- [ ] **Clean up conventions/duplication discovered during investigation.**
  - **Details:** Remove duplicate `SeedNotificationTemplates` definitions (`core/system/notifications/seed.go` vs `core/system/notifications/model/seed.go`); keep one canonical seed path. Convert notification delivery code to `common.SystemError` (no new `fmt.Errorf`). Reconcile registration/policy metadata for internal cleanup handler (`internal` vs `public` rule) and confirm intended access. Verify password-reset token encoding is not double-escaped (`auth` URL-escapes token; template also places it in query param).
  - **Files:** `core/system/notifications/seed.go`, `core/system/notifications/model/seed.go`, `core/runtime/notification/*.go`, `core/system/notifications/service.go`, `core/system/auth/service.go`.

- [~] **Tests / verification.**
  - **Status note:** Router unit tests added; notification/auth/updates packages pass. Still missing: MarkRead ownership regression test, inbox/email sink tests, send handler dispatch-path test, and stream drop/reconnect behavior tests.

## Notes / guardrails

- Do not over-flatten the inbox domain: generalize **delivery**, not the inbox storage/read model.
- External sinks are not idempotent; delivery should carry an idempotency key / dedupe strategy before scheduler/workflow retries rely on it.
- Address validation is per scheme; an admin/system-only delivery message must not become an arbitrary open relay.
- Per-sink capabilities differ (subject/body/attachments vs inbox actions/expiry/ownership) — keep the envelope generic and allow sink-specific options/receipts.
- SMS/webhook/push should be addable by registering a sink + scheme constant, with no core type changes.
