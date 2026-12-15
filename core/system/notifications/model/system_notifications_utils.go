package model

import (
	"context"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/query"
)

// readTTL is how long a notification stays visible after it is read; expired
// notifications are filtered from list/count results and removed by the hourly
// cleanup job.
const readTTL = 30 * 24 * time.Hour

// @note #w1k50b issue : Duplicated properties
// @status resolved
//
// Resolved 2026-11-28: the notifications schema duplicated created_at, which
// is already carried by _metadata_.created. Removed the field and its index
// (v1.0.0 -> v2.0.0 migration strips legacy values from existing documents);
// List now orders by UUIDv7 _id_ and consumers read _metadata_.created.

// List returns the user's notifications, newest first, filtering out expired
// ones that the cleanup job has not deleted yet. Creation time lives in
// _metadata_.created; _id_ is a UUIDv7, so descending ID order is equivalent
// to creation order and uses the primary index.
func (m *SystemNotificationss) List(ctx context.Context, userID string, limit, offset int) ([]*SystemNotifications, error) {
	qb := query.NewQueryBuilder().
		Where("user_id").Eq(userID).
		OrderByDesc("_id_")
	if limit > 0 {
		qb = qb.Limit(limit)
	}
	if offset > 0 {
		qb = qb.Offset(offset)
	}
	q := qb.Build()
	docs, err := m.Read(ctx, &q)
	if err != nil {
		return nil, err
	}
	return filterExpired(docs), nil
}

// CountUnread returns the number of unread notifications for the user.
func (m *SystemNotificationss) CountUnread(ctx context.Context, userID string) (int, error) {
	qb := query.NewQueryBuilder().
		Where("user_id").Eq(userID).
		Where("read").Eq(false)
	q := qb.Build()
	docs, err := m.Read(ctx, &q)
	if err != nil {
		return 0, err
	}
	return len(filterExpired(docs)), nil
}

// MarkRead marks a single notification as read for the owning user and stamps
// its expiry. It scopes by both notification ID and user ID to prevent a caller
// from marking another user's notification.
func (m *SystemNotificationss) MarkRead(ctx context.Context, notificationID, userID string) (bool, error) {
	read := true
	expiresAt := time.Now().Add(readTTL).UnixMilli()
	q := query.NewQueryBuilder().
		Where("_id_").Eq(notificationID).
		Where("user_id").Eq(userID).
		Build()
	updated, err := m.UpdateMany(ctx, q.Filters, &SystemNotifications{
		Read:      &read,
		ExpiresAt: &expiresAt,
	})
	if err != nil {
		return false, err
	}
	return updated > 0, nil
}

// MarkAllRead marks every unread notification of the user as read.
func (m *SystemNotificationss) MarkAllRead(ctx context.Context, userID string) error {
	qb := query.NewQueryBuilder().
		Where("user_id").Eq(userID).
		Where("read").Eq(false)
	read := true
	expiresAt := time.Now().Add(readTTL).UnixMilli()
	_, err := m.UpdateMany(ctx, qb.Build().Filters, &SystemNotifications{
		Read:      &read,
		ExpiresAt: &expiresAt,
	})
	return err
}

// DeleteExpired removes notifications whose expiry has passed.
func (m *SystemNotificationss) DeleteExpired(ctx context.Context) (int, error) {
	q := query.NewQueryBuilder().
		Where("expires_at").Lt(time.Now().UnixMilli()).
		Build()
	return m.DeleteMany(ctx, q.Filters, false)
}

// filterExpired drops notifications past their expiry (readTTL after read).
func filterExpired(docs []*SystemNotifications) []*SystemNotifications {
	now := time.Now().UnixMilli()
	out := make([]*SystemNotifications, 0, len(docs))
	for _, d := range docs {
		if d.ExpiresAt == nil || *d.ExpiresAt > now {
			out = append(out, d)
		}
	}
	return out
}
