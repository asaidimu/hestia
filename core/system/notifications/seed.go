package notifications

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"

	"github.com/asaidimu/hestia/core/system/notifications/model"
)

func SeedNotificationTemplates(ctx context.Context, persist base.Persistence) error {
	return model.SeedNotificationTemplates(ctx, persist)
}
