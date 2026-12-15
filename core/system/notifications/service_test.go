package notifications

import (
	"context"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/internal/testutil"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	notifmodel "github.com/asaidimu/hestia/core/system/notifications/model"
)

func newTestNotificationsService(t *testing.T) *NotificationsService {
	t.Helper()
	notifmodel.DangerouslyResetSystemNotificationssModel()
	p := testutil.NewPersistence(t)
	m, err := notifmodel.InitSystemNotificationssModel(p, zap.NewNop())
	if err != nil {
		t.Fatalf("init model: %v", err)
	}
	return &NotificationsService{model: m, persist: p, log: zap.NewNop()}
}

func TestMarkRead_EnforcesOwnership(t *testing.T) {
	svc := newTestNotificationsService(t)
	ctx := runtimecontext.ContextWithClaims(context.Background(), &abstract.Claims{UserID: "owner"})

	created, err := svc.CreateNotification(ctx, testMsg{}, &notifmodel.NotificationCreate{UserID: "owner", Subject: "hi"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	otherCtx := runtimecontext.ContextWithClaims(context.Background(), &abstract.Claims{UserID: "other"})
	_, err = svc.MarkRead(otherCtx, testMsg{}, &notifmodel.NotificationReadInput{NotificationID: created.ID})
	if err == nil {
		t.Fatal("expected error")
	}
	sysErr, ok := err.(*common.SystemError)
	if !ok || sysErr.Code != "ERR_NOTIFICATION_NOT_FOUND" {
		t.Fatalf("err=%v", err)
	}

	// owner can mark read
	_, err = svc.MarkRead(ctx, testMsg{}, &notifmodel.NotificationReadInput{NotificationID: created.ID})
	if err != nil {
		t.Fatalf("owner mark read: %v", err)
	}
}

type testMsg struct{}

func (testMsg) ID() string                             { return "m1" }
func (testMsg) Name() string                           { return "test" }
func (testMsg) Context() context.Context               { return context.Background() }
func (testMsg) Input() data.Documenter                 { return data.MustNewDocument(map[string]any{}) }
func (testMsg) InputChannel() <-chan abstract.StreamItem { return nil }
func (testMsg) BlobInputChannel() <-chan abstract.Blob { return nil }
func (testMsg) TenantID() string                       { return "" }
func (testMsg) TraceID() string                        { return "" }
func (testMsg) RequestID() string                      { return "" }
func (testMsg) SourceIP() string                       { return "" }
func (testMsg) UserAgent() string                      { return "" }
func (testMsg) ResourceID() string                     { return "" }
func (testMsg) SessionID() string                      { return "" }
