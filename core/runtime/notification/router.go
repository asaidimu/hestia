package notification

import (
	"context"
	"sync"

	"github.com/asaidimu/go-anansi/v8/core/common"

	"github.com/asaidimu/hestia/core/abstract"
)

// router is the scheme-keyed notification registry. It routes one
// Notification to one or more addressable sink destinations.
type router struct {
	mu    sync.RWMutex
	sinks map[abstract.DestinationScheme]abstract.NotificationSink
}

var _ abstract.NotificationRouter = (*router)(nil)

func NewRouter() abstract.NotificationRouter {
	return &router{sinks: make(map[abstract.DestinationScheme]abstract.NotificationSink)}
}

func (r *router) RegisterSink(sink abstract.NotificationSink) {
	if sink == nil {
		return
	}
	scheme, ok := abstract.NormalizeDestinationScheme(sink.Scheme())
	if !ok {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sinks[scheme] = sink
}

func (r *router) Send(ctx context.Context, n abstract.Notification) ([]abstract.DeliveryReceipt, error) {
	if len(n.To) == 0 {
		return nil, common.NewSystemError("ERR_NOTIFICATION_NO_DESTINATIONS", "notification has no destinations").
			WithOperation("NotificationRouter.Send")
	}

	r.mu.RLock()
	sinks := make(map[abstract.DestinationScheme]abstract.NotificationSink, len(r.sinks))
	for scheme, sink := range r.sinks {
		sinks[scheme] = sink
	}
	r.mu.RUnlock()

	receipts := make([]abstract.DeliveryReceipt, 0, len(n.To))
	var firstErr error
	for _, dest := range n.To {
		scheme, ok := abstract.NormalizeDestinationScheme(dest.Scheme)
		receipt := abstract.DeliveryReceipt{Scheme: scheme, Address: dest.Address, Status: "failed"}
		if !ok {
			receipt.Error = "invalid destination scheme"
		} else if dest.Address == "" {
			receipt.Error = "destination address is required"
		} else if sink, ok := sinks[scheme]; !ok || sink == nil {
			receipt.Error = "no sink registered for scheme"
		} else if err := sink.Deliver(ctx, n, abstract.NotificationDestination{Scheme: scheme, Address: dest.Address}); err != nil {
			receipt.Error = err.Error()
		} else {
			receipt.Status = "delivered"
		}
		receipts = append(receipts, receipt)
		if receipt.Error != "" && firstErr == nil {
			firstErr = common.NewSystemError("ERR_NOTIFICATION_DELIVERY_FAILED", "one or more notification destinations failed").
				WithOperation("NotificationRouter.Send").
				WithPath(dest.Address).
				WithIssue(common.Issue{Message: receipt.Error, Path: string(receipt.Scheme)})
		}
	}
	return receipts, firstErr
}
