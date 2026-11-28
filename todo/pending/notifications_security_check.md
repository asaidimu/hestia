
The following issues were discovered in the notification system. Further 
investigation is neccessary.

A. Notification ownership
Security concern

In MarkRead, the authenticated user is verified, but the resulting update is performed using only the notification ID.
s.model.MarkRead(ctx, input.NotificationID)


Unlike MarkAllRead, which filters by user ID, this operation doesn't appear to verify that the notification belongs to the authenticated user.

I'd fix this by making the update conditional on both notification ID and recipient ID.

B. Stream backpressure
Investigate

The stream uses:
sink := streamsink.New[*document.Document](64)
sink.TrySend(doc)


The important question is what happens when the buffer fills.

If TrySend drops messages rather than blocking, a slow client could silently miss notifications.

Persistence provides a recovery mechanism through notification:list, but the frontend needs to reconcile after reconnecting.

C. Stream initialization
Investigate

The stream subscribes to creation events and then waits for the input channel before considering the stream live.

I would verify the lifecycle carefully, especially the ordering of subscription, client acknowledgement, and initial list retrieval.

The stream itself doesn't replay historical notifications. That responsibility belongs to the list operation.
