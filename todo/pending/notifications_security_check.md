
The following issues were discovered in the notification system. Further 
investigation is neccessary.

A. Notification ownership
Security concern (partially addressed 2026-12-16)

MarkRead now scopes update by notification ID + authenticated user ID and returns not-found when not owned (`core/system/notifications/model/system_notifications_utils.go`, `core/system/notifications/service.go`). Remaining: add a regression test proving a user cannot mark another user's notification read.

B. Stream backpressure
Investigate (partially addressed 2026-12-16)

Stream still uses `streamsink.New[*document.Document](64)` + `TrySend` (drop on full/closed). Drops are now logged on stream close and per dropped event; no client-visible signal/replay. `notification:list` remains hardcoded newest 50/no pagination, so recovery is incomplete for high-volume inboxes.

C. Stream initialization
Investigate

The stream subscribes to creation events and then waits for the input channel before considering the stream live.

I would verify the lifecycle carefully, especially the ordering of subscription, client acknowledgement, and initial list retrieval.

The stream itself doesn't replay historical notifications. That responsibility belongs to the list operation.
