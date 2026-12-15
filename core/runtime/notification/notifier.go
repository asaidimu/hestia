package notification

import "github.com/asaidimu/hestia/core/abstract"

// New returns a NotificationRouter. Kept as New for compatibility with existing
// wiring sites; prefer NewRouter in new code.
func New(resolver abstract.TemplateResolver) abstract.NotificationRouter {
	_ = resolver
	return NewRouter()
}
