package notifications

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/document"
	persistence "github.com/asaidimu/go-anansi/v8/core/persistence/base"

	"github.com/asaidimu/hestia/core/abstract"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	"github.com/asaidimu/hestia/core/runtime/streamsink"
	"github.com/asaidimu/hestia/core/system/notifications/model"

	"go.uber.org/zap"
)

// NotificationsService is the service for the notifications domain. It owns
// inbox notification state (_notifications_) and routes outbound Notifications
// to addressable sinks via the NotificationRouter.
type NotificationsService struct {
	model   *model.SystemNotificationss
	persist persistence.Persistence
	router  abstract.NotificationRouter
	log     *zap.Logger
}

func NewNotificationsService(rt abstract.Container) (*NotificationsService, error) {
	persist := abstract.MustResolve[persistence.Persistence](rt)
	logger := abstract.MustResolve[*zap.Logger](rt)
	router, _ := abstract.Resolve[abstract.NotificationRouter](rt)

	m, err := model.InitSystemNotificationssModel(persist, logger)
	if err != nil {
		return nil, err
	}
	return &NotificationsService{model: m, persist: persist, router: router, log: logger}, nil
}

func userIDFrom(ctx context.Context, msg abstract.Message) (string, error) {
	claims, ok := runtimecontext.ClaimsFromContext(ctx)
	if !ok || claims.UserID == "" {
		return "", common.NewSystemError("UNAUTHENTICATED", "authentication required")
	}
	return claims.UserID, nil
}

// validateNotificationActions rejects actions that have neither a message nor
// a URL, and requires message actions to name a well-formed message.
func validateNotificationActions(actions []model.NotificationAction) *common.SystemError {
	for i, a := range actions {
		if a.Label == "" {
			return common.NewSystemError("ERR_NOTIFICATION_ACTION_INVALID", "notification action label is required").WithPath(fmt.Sprintf("actions[%d].label", i))
		}
		hasMessage := a.Message != nil && *a.Message != ""
		hasURL := a.URL != nil && *a.URL != ""
		if !hasMessage && !hasURL {
			return common.NewSystemError("ERR_NOTIFICATION_ACTION_INVALID", "notification action must define message or url").WithPath(fmt.Sprintf("actions[%d]", i))
		}
		if hasMessage {
			parts := strings.SplitN(*a.Message, ":", 4)
			if len(parts) != 4 || slices.Contains(parts, "") {
				return common.NewSystemError("ERR_NOTIFICATION_ACTION_INVALID", "notification action message must be a valid message name").WithPath(fmt.Sprintf("actions[%d].message", i))
			}
		}
	}
	return nil
}

func validateAbstractNotificationActions(actions []abstract.NotificationAction) *common.SystemError {
	for i, a := range actions {
		if strings.TrimSpace(a.Label) == "" {
			return common.NewSystemError("ERR_NOTIFICATION_ACTION_INVALID", "notification action label is required").WithPath(fmt.Sprintf("actions[%d].label", i))
		}
		hasMessage := strings.TrimSpace(a.Message) != ""
		hasURL := strings.TrimSpace(a.URL) != ""
		if !hasMessage && !hasURL {
			return common.NewSystemError("ERR_NOTIFICATION_ACTION_INVALID", "notification action must define message or url").WithPath(fmt.Sprintf("actions[%d]", i))
		}
		if hasMessage {
			parts := strings.Split(a.Message, ":")
			if len(parts) != 4 || slices.Contains(parts, "") {
				return common.NewSystemError("ERR_NOTIFICATION_ACTION_INVALID", "notification action message must be a valid message name").WithPath(fmt.Sprintf("actions[%d].message", i))
			}
		}
	}
	return nil
}

// CreateNotification creates an in-app notification for a user. Content is
// taken verbatim from the payload (no template rendering); channel fan-out via
// the notifier remains an internal concern. Administrator-gated because it
// targets arbitrary users.
//
// @hestia.register(
//
//	name="system:notifications:notification:create",
//	intent="create",
//	rule="root",
//	description="Create an in-app notification for a user",
//
// )
func (s *NotificationsService) CreateNotification(ctx context.Context, msg abstract.Message, input *model.NotificationCreate) (*model.SystemNotifications, error) {
	if input.UserID == "" {
		return nil, common.NewSystemError("ERR_NOTIFICATION_USER_ID_REQUIRED", "user_id is required").
			WithOperation("NotificationsService.CreateNotification")
	}
	if input.Subject == "" {
		return nil, common.NewSystemError("ERR_NOTIFICATION_SUBJECT_REQUIRED", "subject is required").
			WithOperation("NotificationsService.CreateNotification")
	}
	if err := validateNotificationActions(input.Actions); err != nil {
		return nil, err.WithOperation("NotificationsService.CreateNotification")
	}

	ntype := "manual"
	if input.Type != nil && *input.Type != "" {
		ntype = *input.Type
	}

	read := false
	n := &model.SystemNotifications{
		UserID:  input.UserID,
		Type:    ntype,
		Subject: input.Subject,
		Data:    input.Data,
		Actions: input.Actions,
		Read:    &read,
	}
	if input.Body != nil && *input.Body != "" {
		n.Body = input.Body
	}
	if input.ExpiresAt != nil {
		n.ExpiresAt = input.ExpiresAt
	}
	if tenantID := runtimecontext.GetTenantID(ctx); tenantID != "" {
		n.TenantID = &tenantID
	}

	created, err := s.model.Create(ctx, n)
	if err != nil {
		return nil, common.SystemErrorFrom(err).WithOperation("NotificationsService.CreateNotification").WithMessage("create notification failed")
	}
	return created, nil
}

// ListNotifications lists notifications for the current user.
//
// @hestia.register(
//
//	name="system:notifications:notification:list",
//	intent="read",
//	rule="authenticated",
//	description="List notifications for the current user",
//
// )
func (s *NotificationsService) ListNotifications(ctx context.Context, msg abstract.Message, input *model.NotificationListInput) ([]*document.Document, error) {
	userID, err := userIDFrom(ctx, msg)
	if err != nil {
		return nil, err
	}

	models, err := s.model.List(ctx, userID, 50, 0)
	if err != nil {
		return nil, common.SystemErrorFrom(err).WithOperation("NotificationsService.ListNotifications").WithMessage("list notifications failed")
	}
	docs := make([]*document.Document, len(models))
	for i, n := range models {
		docs[i], err = n.Document()
		if err != nil {
			return nil, common.SystemErrorFrom(err).WithOperation("NotificationsService.ListNotifications").WithMessage("encode notification failed")
		}
	}
	return docs, nil
}

// SendNotification routes a Notification to its addressable destinations.
// Inbox destinations are materialized by the inbox sink; external destinations
// (e.g. email) are delivered by their registered sink. This is the side-effect
// delivery path; inbox record lifecycle remains on notification:* messages.
//
// @hestia.register(
//
//	name="system:notifications:notification:send",
//	intent="create",
//	rule="root",
//	internal="true",
//	description="Route a notification to addressable sink destinations",
//
// )
func (s *NotificationsService) SendNotification(ctx context.Context, msg abstract.Message, input *model.NotificationSendInput) (*model.NotificationSendOutput, error) {
	if s.router == nil {
		return nil, common.NewSystemError("ERR_NOTIFICATION_ROUTER_UNAVAILABLE", "notification router is not configured").
			WithOperation("NotificationsService.SendNotification")
	}
	if input == nil {
		return nil, common.NewSystemError("ERR_NOTIFICATION_REQUIRED", "notification is required").
			WithOperation("NotificationsService.SendNotification")
	}
	n := input.ToNotification()
	if n.Template == "" {
		return nil, common.NewSystemError("ERR_NOTIFICATION_TEMPLATE_REQUIRED", "template is required").
			WithOperation("NotificationsService.SendNotification")
	}
	if len(n.To) == 0 {
		return nil, common.NewSystemError("ERR_NOTIFICATION_NO_DESTINATIONS", "notification has no destinations").
			WithOperation("NotificationsService.SendNotification")
	}
	if err := validateAbstractNotificationActions(n.Actions); err != nil {
		return nil, err.WithOperation("NotificationsService.SendNotification")
	}
	if n.TenantID == "" {
		n.TenantID = runtimecontext.GetTenantID(ctx)
	}
	receipts, err := s.router.Send(ctx, n)
	out := document.New(&model.NotificationSendOutput{Receipts: receipts})
	if err != nil {
		return out, err
	}
	return out, nil
}

// @note #markread-does-not-enforce-notifi-0ca4e474 issue : MarkRead does not enforce notification ownership
// @status resolved
// @priority high
// @tags #security #notifications
//
// MarkRead authenticates the caller but updates by notification ID only
// (model.MarkRead takes only notificationID). Unlike List/CountUnread/MarkAllRead,
// there is no user_id ownership constraint, so any authenticated user who
// knows/guesses another user's notification ID can mark it read and stamp
// expires_at.
//
// Fixed: MarkRead now scopes the update to (notification_id AND user_id) via
// model.MarkRead and returns ERR_NOTIFICATION_NOT_FOUND when the notification
// does not belong to the caller.

// @hestia.register(
//
//	name="system:notifications:notification:read",
//	intent="update",
//	rule="authenticated",
//	description="Mark a notification as read",
//	resource_id="notification_id",
//
// )
// MarkRead marks a notification as read for the authenticated owner.
func (s *NotificationsService) MarkRead(ctx context.Context, msg abstract.Message, input *model.NotificationReadInput) (*model.MessageOutput, error) {
	userID, err := userIDFrom(ctx, msg)
	if err != nil {
		return nil, err
	}
	if input.NotificationID == "" {
		return nil, common.NewSystemError("ERR_NOTIFICATION_ID_REQUIRED", "notification_id is required").
			WithOperation("NotificationsService.MarkRead")
	}
	updated, err := s.model.MarkRead(ctx, input.NotificationID, userID)
	if err != nil {
		return nil, common.SystemErrorFrom(err).WithOperation("NotificationsService.MarkRead").WithMessage("mark notification read failed")
	}
	if !updated {
		return nil, common.NewSystemError("ERR_NOTIFICATION_NOT_FOUND", "notification not found").
			WithOperation("NotificationsService.MarkRead").
			WithPath(input.NotificationID)
	}
	return document.New(&model.MessageOutput{Message: "ok"}), nil
}

// MarkAllRead marks all notifications as read for the current user.
//
// @hestia.register(
//
//	name="system:notifications:read:all",
//	intent="update",
//	rule="authenticated",
//	description="Mark all notifications as read",
//
// )
func (s *NotificationsService) MarkAllRead(ctx context.Context, msg abstract.Message, input *model.NotificationMarkAllReadInput) (*model.MessageOutput, error) {
	userID, err := userIDFrom(ctx, msg)
	if err != nil {
		return nil, err
	}

	if err := s.model.MarkAllRead(ctx, userID); err != nil {
		return nil, common.SystemErrorFrom(err).WithOperation("NotificationsService.MarkAllRead").WithMessage("mark all notifications read failed")
	}
	return document.New(&model.MessageOutput{Message: "ok"}), nil
}

// CountUnread counts unread notifications for the current user.
//
// @hestia.register(
//
//	name="system:notifications:unread:count",
//	intent="read",
//	rule="authenticated",
//	description="Count unread notifications",
//
// )
func (s *NotificationsService) CountUnread(ctx context.Context, msg abstract.Message, input *model.NotificationUnreadCountInput) (*model.UnreadCountDocument, error) {
	userID, err := userIDFrom(ctx, msg)
	if err != nil {
		return nil, err
	}

	count, err := s.model.CountUnread(ctx, userID)
	if err != nil {
		return nil, common.SystemErrorFrom(err).WithOperation("NotificationsService.CountUnread").WithMessage("count unread notifications failed")
	}
	return document.New(&model.UnreadCountDocument{Count: int64(count)}), nil
}

// Stream streams new notifications for the authenticated user in real-time.
//
// @hestia.register(
//
//	name="system:notifications:notification:stream",
//	intent="stream",
//	rule="authenticated",
//	description="Stream new notifications for the current user",
//	input="model.NotificationStreamInput",
//
// @note #notification-stream-silently-dro-c1b50f10 issue : Notification stream silently drops events under backpressure
// @priority medium
// @tags #performance #notifications #streaming
//
// Stream uses streamsink.New[*document.Document](64) and sink.TrySend(doc), which is non-blocking and drops when the buffer is full/closed. Drops are logged on close but not surfaced to the client. A slow SSE client can miss notifications.
//
// Mitigations to consider: expose drop metric, document that clients must reconcile via notification:list on (re)connect, and/or use a resumable cursor/replay strategy. Note list is currently capped (50 newest, no pagination args), so recovery after drops/disconnects is incomplete for high-volume inboxes.
//
//	output="model.NotificationStreamOutput",
//
// )
func (s *NotificationsService) Stream(ctx context.Context, msg abstract.Message, input *model.NotificationStreamInput) (*abstract.Result, error) {
	userID, err := userIDFrom(ctx, msg)
	if err != nil {
		return nil, err
	}

	sink := streamsink.New[*document.Document](64)

	subID := s.model.Subscribe(ctx, persistence.SubscriptionOptions{
		Event: persistence.DocumentCreateSuccess,
		Callback: func(_ context.Context, event persistence.PersistenceEvent) error {
			outMap, ok := event.Output.(map[string]any)
			if !ok {
				return nil
			}
			dataRaw, ok := outMap["data"]
			if !ok {
				return nil
			}
			dataMap, ok := dataRaw.(map[string]any)
			if !ok || dataMap == nil {
				return nil
			}
			uid, _ := dataMap["user_id"].(string)
			if uid != userID {
				return nil
			}
			doc := document.NewRecordView(dataMap, context.Background())
			if !sink.TrySend(doc) {
				s.log.Warn("notification stream dropped event", zap.String("user_id", userID))
			}
			return nil
		},
	})

	go func() {
		cleanup := func() {
			s.model.Unsubscribe(ctx, subID)
			sink.Close()
			if dropped := sink.Dropped(); dropped > 0 {
				s.log.Warn("notification stream dropped events", zap.String("user_id", userID), zap.Uint64("dropped", dropped))
			}
		}

		select {
		case <-msg.InputChannel():
		case <-ctx.Done():
			cleanup()
			// Phase 1 ended by client disconnect: the stream never went live.
			return
		}

		// Phase 2: stream is live. Only close when the client goes away.
		<-ctx.Done()
		cleanup()
	}()

	return &abstract.Result{DocumentChannel: sink.Channel()}, nil
}

// CleanupExpired deletes expired notifications.
//
// @hestia.register(
//
//	name="system:notifications:notification:cleanup",
//	intent="create",
//	rule="public",
//	internal="true",
//	description="Delete expired notifications",
//
// )
func (s *NotificationsService) CleanupExpired(ctx context.Context, msg abstract.Message) error {
	_, err := s.model.DeleteExpired(ctx)
	return err
}
