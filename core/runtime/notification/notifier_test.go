package notification

import (
	"context"
	"testing"

	"github.com/asaidimu/hestia/core/abstract"
)

type testSink struct {
	scheme abstract.DestinationScheme
	sent   []abstract.NotificationDestination
	err    error
}

func (s *testSink) Scheme() abstract.DestinationScheme { return s.scheme }
func (s *testSink) Deliver(_ context.Context, _ abstract.Notification, dest abstract.NotificationDestination) error {
	s.sent = append(s.sent, dest)
	return s.err
}

func TestRouter_SendsToRegisteredSink(t *testing.T) {
	r := NewRouter()
	sink := &testSink{scheme: abstract.SchemeEmail}
	r.RegisterSink(sink)

	receipts, err := r.Send(context.Background(), abstract.Notification{
		To:       []abstract.NotificationDestination{{Scheme: abstract.SchemeEmail, Address: "test@example.com"}},
		Template: "welcome",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(sink.sent) != 1 || sink.sent[0].Address != "test@example.com" {
		t.Fatalf("sent=%+v", sink.sent)
	}
	if len(receipts) != 1 || receipts[0].Status != "delivered" {
		t.Fatalf("receipts=%+v", receipts)
	}
}

func TestRouter_UnknownSchemeReturnsReceiptError(t *testing.T) {
	r := NewRouter()
	receipts, err := r.Send(context.Background(), abstract.Notification{
		To:       []abstract.NotificationDestination{{Scheme: abstract.DestinationScheme("sms"), Address: "+1"}},
		Template: "welcome",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if len(receipts) != 1 || receipts[0].Status != "failed" {
		t.Fatalf("receipts=%+v", receipts)
	}
}

func TestRouter_NoDestinationsErrors(t *testing.T) {
	r := NewRouter()
	_, err := r.Send(context.Background(), abstract.Notification{Template: "welcome"})
	if err == nil {
		t.Fatal("expected error")
	}
}
