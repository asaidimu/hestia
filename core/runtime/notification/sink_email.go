package notification

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/common"

	"github.com/asaidimu/hestia/core/abstract"
)

type emailSink struct {
	mailer   abstract.Mailer
	resolver abstract.TemplateResolver
}

func NewEmailSink(mailer abstract.Mailer, resolver abstract.TemplateResolver) abstract.NotificationSink {
	return &emailSink{mailer: mailer, resolver: resolver}
}

func (s *emailSink) Scheme() abstract.DestinationScheme { return abstract.SchemeEmail }

func (s *emailSink) Deliver(ctx context.Context, n abstract.Notification, dest abstract.NotificationDestination) error {
	scheme, _ := abstract.NormalizeDestinationScheme(dest.Scheme)
	if scheme != abstract.SchemeEmail {
		return common.NewSystemError("ERR_NOTIFICATION_SCHEME_MISMATCH", "email sink received non-email destination").
			WithOperation("EmailSink.Deliver")
	}
	if dest.Address == "" {
		return common.NewSystemError("ERR_NOTIFICATION_ADDRESS_REQUIRED", "email destination requires an email address").
			WithOperation("EmailSink.Deliver")
	}
	if s.mailer == nil {
		return nil
	}

	subject, body, err := s.resolver.Render(ctx, abstract.SchemeEmail, n.Template, n.Data)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("EmailSink.Deliver").WithMessage("render notification template failed")
	}
	if body == "" {
		return common.NewSystemError("ERR_NOTIFICATION_TEMPLATE_MISSING", "email template body is empty").
			WithOperation("EmailSink.Deliver").
			WithPath(n.Template)
	}

	if err := s.mailer.Send(dest.Address, subject, body); err != nil {
		return common.SystemErrorFrom(err).WithOperation("EmailSink.Deliver").WithMessage("send email failed")
	}
	return nil
}
