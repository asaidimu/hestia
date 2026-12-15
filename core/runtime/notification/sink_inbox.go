package notification

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/persistence/base"

	"github.com/asaidimu/hestia/core/abstract"
)

const notificationsCollectionName = "_notifications_"

type inboxSink struct {
	persist  base.Persistence
	resolver abstract.TemplateResolver
}

func NewInboxSink(persist base.Persistence, resolver abstract.TemplateResolver) abstract.NotificationSink {
	return &inboxSink{persist: persist, resolver: resolver}
}

func (s *inboxSink) Scheme() abstract.DestinationScheme { return abstract.SchemeInbox }

func (s *inboxSink) Deliver(ctx context.Context, n abstract.Notification, dest abstract.NotificationDestination) error {
	scheme, _ := abstract.NormalizeDestinationScheme(dest.Scheme)
	if scheme != abstract.SchemeInbox {
		return common.NewSystemError("ERR_NOTIFICATION_SCHEME_MISMATCH", "inbox sink received non-inbox destination").
			WithOperation("InboxSink.Deliver")
	}
	if dest.Address == "" {
		return common.NewSystemError("ERR_NOTIFICATION_ADDRESS_REQUIRED", "inbox destination requires a user ID address").
			WithOperation("InboxSink.Deliver")
	}

	col, err := s.persist.Collection(ctx, notificationsCollectionName)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("InboxSink.Deliver").WithMessage("open notifications collection failed")
	}

	subject, body, err := s.resolver.Render(ctx, abstract.SchemeInbox, n.Template, n.Data)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("InboxSink.Deliver").WithMessage("render notification template failed")
	}
	if subject == "" {
		subject = n.Template
	}
	if body == "" {
		body = subject
	}

	doc := data.MustNewDocument(map[string]any{
		"user_id": dest.Address,
		"type":    n.Template,
		"subject": subject,
		"body":    body,
		"data":    n.Data,
		"read":    false,
	})
	if len(n.Actions) > 0 {
		actions := make([]map[string]any, 0, len(n.Actions))
		for _, a := range n.Actions {
			m := map[string]any{"label": a.Label}
			if a.Message != "" {
				m["message"] = a.Message
				if len(a.Arguments) > 0 {
					m["arguments"] = a.Arguments
				}
			}
			if a.URL != "" {
				m["url"] = a.URL
			}
			actions = append(actions, m)
		}
		doc.Set("actions", actions)
	}
	if n.TenantID != "" {
		doc.Set("tenant_id", n.TenantID)
	}

	_, err = col.CreateOne(ctx, doc)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("InboxSink.Deliver").WithMessage("create inbox notification failed")
	}
	return nil
}
