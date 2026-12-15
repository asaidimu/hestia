package model

import (
	"github.com/asaidimu/go-anansi/v8/core/document"

	"github.com/asaidimu/hestia/core/abstract"
)

type NotificationSendOutput struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Receipts               []abstract.DeliveryReceipt `anansi:"receipts,required=true" json:"receipts"`
}
