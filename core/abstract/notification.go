package abstract

import (
	"context"
	"strings"
	"time"
)

// DestinationScheme identifies a notification sink/destination kind. Values are
// string-backed so modules can define their own schemes, but call sites should
// use typed constants. The router registry is the source of truth for which
// schemes are available.
type DestinationScheme string

const (
	// SchemeInbox delivers into Hestia's persisted notification inbox.
	SchemeInbox DestinationScheme = "inbox"
	// SchemeEmail delivers to an SMTP address.
	SchemeEmail DestinationScheme = "email"
)

// NormalizeDestinationScheme canonicalizes a scheme value for registration and
// routing. It returns false for empty values.
func NormalizeDestinationScheme(scheme DestinationScheme) (DestinationScheme, bool) {
	s := DestinationScheme(strings.ToLower(strings.TrimSpace(string(scheme))))
	return s, s != ""
}

// NotificationDestination is an addressable sink target. The meaning of
// Address is scheme-defined (user ID for inbox, email address for email, etc.).
type NotificationDestination struct {
	Scheme  DestinationScheme `anansi:"scheme,required=true" json:"scheme" input:"payload.to.scheme"`
	Address string            `anansi:"address,required=true" json:"address" input:"payload.to.address"`
}

// NotificationAction is a suggested action attached to a notification. A
// client renders it as a button: Message (with Arguments) dispatches a
// registered message through the normal dispatcher/policy chain under the
// caller's identity (server never executes actions); URL is a plain link
// destination. At least one of Message or URL should be set.
type NotificationAction struct {
	// Label is the human-readable button text, e.g. "Apply update".
	Label string `anansi:"label,required=true" json:"label" input:"payload.actions.label"`
	// Message is a registered dispatcher message name, e.g.
	// "system:updates:update:apply". Invocation is authorized by the policy
	// engine like any other dispatch.
	Message string `anansi:"message,required=false,omitempty" json:"message,omitempty" input:"payload.actions.message"`
	// Arguments is the message input payload (arguments + body) to dispatch.
	Arguments map[string]any `anansi:"arguments,required=false,omitempty" json:"arguments,omitempty" input:"payload.actions.arguments"`
	// URL is a link destination for actions that open a page instead of
	// dispatching a message.
	URL string `anansi:"url,required=false,omitempty" json:"url,omitempty" input:"payload.actions.url"`
}

// Notification is the routable notification envelope. It describes what should
// be delivered; sinks decide how a destination of their scheme is reached.
type Notification struct {
	ID             string                    `anansi:"id,required=false,omitempty" json:"id,omitempty" input:"payload.id"`
	TenantID       string                    `anansi:"tenant_id,required=false,omitempty" json:"tenant_id,omitempty" input:"payload.tenant_id"`
	To             []NotificationDestination `anansi:"to,required=true" json:"to" input:"payload.to"`
	Template       string                    `anansi:"template,required=true" json:"template" input:"payload.template"`
	Data           map[string]any            `anansi:"data,required=false,omitempty" json:"data,omitempty" input:"payload.data"`
	Actions        []NotificationAction      `anansi:"actions,required=false,omitempty" json:"actions,omitempty" input:"payload.actions"`
	IdempotencyKey string                    `anansi:"idempotency_key,required=false,omitempty" json:"idempotency_key,omitempty" input:"payload.idempotency_key"`
	CreatedAt      time.Time                 `anansi:"-" json:"-"`
}

// DeliveryReceipt reports the outcome for one destination delivery attempt.
type DeliveryReceipt struct {
	Scheme  DestinationScheme `anansi:"scheme,required=true" json:"scheme"`
	Address string            `anansi:"address,required=true" json:"address"`
	Status  string            `anansi:"status,required=true" json:"status"`
	Error   string            `anansi:"error,required=false,omitempty" json:"error,omitempty"`
}

// NotificationSink delivers a notification to one destination scheme.
type NotificationSink interface {
	Scheme() DestinationScheme
	Deliver(ctx context.Context, n Notification, dest NotificationDestination) error
}

// Mailer sends emails. notification depends on this interface instead of the
// concrete runtime.Mailer to avoid a parent-package import.
type Mailer interface {
	Send(to, subject, body string) error
}

// TemplateResolver renders notification subject/body from a named template.
// Implementations load template definitions from storage and resolve them
// against the provided data.
type TemplateResolver interface {
	Render(ctx context.Context, scheme DestinationScheme, name string, data map[string]any) (subject, body string, err error)
}

// NotificationRouter routes notifications to registered sinks.
type NotificationRouter interface {
	RegisterSink(sink NotificationSink)
	Send(ctx context.Context, n Notification) ([]DeliveryReceipt, error)
}
