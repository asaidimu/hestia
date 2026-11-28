package notifications

import (
	"context"
	"fmt"
	"runtime"
	"testing"

	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/internal/testutil"
	"github.com/asaidimu/hestia/core/system/notifications/model"
)

// TestCreateNotificationGoroutineStability pins a regression guard for the
// go-anansi transaction-watcher leak (#tx-watcher-goroutine-leak): every
// top-level write used to park one goroutine forever on ctx.Done() for
// uncancelable contexts. Fixed in go-anansi v8.5.10.
func TestCreateNotificationGoroutineStability(t *testing.T) {
	p := testutil.NewPersistence(t)
	m, err := model.InitSystemNotificationssModel(p, zap.NewNop())
	if err != nil {
		t.Fatalf("init model: %v", err)
	}
	svc := &NotificationsService{model: m}
	ctx := context.Background()

	runtime.GC()
	before := runtime.NumGoroutine()
	for i := 0; i < 100; i++ {
		if _, err := svc.CreateNotification(ctx, nil, &model.NotificationCreate{
				UserID:  "goroutine-stability",
				Subject: fmt.Sprintf("note %d", i),
		}); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	runtime.GC()
	if after := runtime.NumGoroutine(); after > before+2 {
		t.Fatalf("goroutines before=%d after=%d: write path leaks goroutines", before, after)
	}

	// w1k50b: created_at was removed in favour of _metadata_.created. Verify
	// List still returns newest-first using UUIDv7 _id_ ordering, and that the
	// metadata timestamp is present.
	const orderUser = "order-test"
	for _, subject := range []string{"first", "second", "third"} {
		if _, err := svc.CreateNotification(ctx, nil, &model.NotificationCreate{
			UserID:  orderUser,
			Subject: subject,
		}); err != nil {
			t.Fatalf("create %q: %v", subject, err)
		}
	}
	docs, err := m.List(ctx, orderUser, 10, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(docs) != 3 {
		t.Fatalf("got %d notifications, want 3", len(docs))
	}
	for i, want := range []string{"third", "second", "first"} {
		if docs[i].Subject != want {
			t.Errorf("notification %d subject = %q, want %q", i, docs[i].Subject, want)
		}
		if docs[i].Metadata == nil || docs[i].Metadata.Created == "" {
			t.Errorf("notification %d has no _metadata_.created", i)
		}
	}
}
