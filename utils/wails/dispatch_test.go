package wails

import (
	"context"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	"go.uber.org/zap"
)

type rejectDispatcher struct{ err error }

func (d rejectDispatcher) Send(context.Context, abstract.Message, abstract.CompletionFunc) error {
	return d.err
}

// A Wails binding must resolve domain errors as structured data. Wails v3
// rejects the JavaScript promise when a bound Go method returns a non-nil
// error, which would erase the status/code and turn a 401 into a generic
// DISPATCH_ERROR. See #wails-dispatch-domain-errors-20261208-001.
func TestDispatchEncodesDomainErrorsWithoutReturningGoError(t *testing.T) {
	_ = data.ConfigureDocumentFactory(data.DocumentFactoryConfig{}, zap.NewNop())

	a := New(Options{
		Dispatcher: rejectDispatcher{
			err: runtime.ErrUnauthorized.WithMessage("no active session"),
		},
	})

	resp, err := a.Dispatch(Request{Name: "system:auth:session:get"})
	if err != nil {
		t.Fatalf("Dispatch returned a Go error: %v", err)
	}
	if resp.Status != 401 {
		t.Fatalf("status = %d, want 401", resp.Status)
	}

	data, _ := resp.Data.(map[string]any)
	errData, _ := data["error"].(map[string]any)
	if got := errData["code"]; got != "UNAUTHORIZED" {
		t.Fatalf("code = %v, want UNAUTHORIZED", got)
	}
	if got := errData["message"]; got != "no active session [UNAUTHORIZED]" {
		t.Fatalf("message = %v, want the SystemError text", got)
	}
}
