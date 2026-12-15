package model

import "github.com/asaidimu/hestia/core/abstract"

type NotificationSendInput struct {
	ID             string                             `anansi:"id,required=false,omitempty" json:"id,omitempty" input:"payload.id"`
	TenantID       string                             `anansi:"tenant_id,required=false,omitempty" json:"tenant_id,omitempty" input:"payload.tenant_id"`
	To             []abstract.NotificationDestination `anansi:"to,required=true" json:"to" input:"payload.to"`
	Template       string                             `anansi:"template,required=true" json:"template" input:"payload.template"`
	Data           map[string]any                     `anansi:"data,required=false,omitempty" json:"data,omitempty" input:"payload.data"`
	Actions        []abstract.NotificationAction      `anansi:"actions,required=false,omitempty" json:"actions,omitempty" input:"payload.actions"`
	IdempotencyKey string                             `anansi:"idempotency_key,required=false,omitempty" json:"idempotency_key,omitempty" input:"payload.idempotency_key"`
}

func (in *NotificationSendInput) ToNotification() abstract.Notification {
	if in == nil {
		return abstract.Notification{}
	}
	return abstract.Notification{
		ID:             in.ID,
		TenantID:       in.TenantID,
		To:             in.To,
		Template:       in.Template,
		Data:           in.Data,
		Actions:        in.Actions,
		IdempotencyKey: in.IdempotencyKey,
	}
}
