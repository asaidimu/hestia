package store

import (
	"context"
	"errors"
	"testing"

	bserrors "github.com/asaidimu/blobs/errors"
	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/internal/testutil"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

type hydratorInput struct {
	NS string `input:"arguments.ns"`
}

type hydratorMessage struct {
	input data.Documenter
	name  string
}

func (m hydratorMessage) ID() string                               { return "" }
func (m hydratorMessage) Name() string                             { return m.name }
func (m hydratorMessage) Context() context.Context                 { return context.Background() }
func (m hydratorMessage) Input() data.Documenter                   { return m.input }
func (m hydratorMessage) InputChannel() <-chan abstract.StreamItem { return nil }
func (m hydratorMessage) BlobInputChannel() <-chan abstract.Blob   { return nil }
func (m hydratorMessage) TenantID() string                         { return "" }
func (m hydratorMessage) TraceID() string                          { return "" }
func (m hydratorMessage) RequestID() string                        { return "" }
func (m hydratorMessage) SourceIP() string                         { return "" }
func (m hydratorMessage) UserAgent() string                        { return "" }
func (m hydratorMessage) ResourceID() string                       { return "" }
func (m hydratorMessage) SessionID() string                        { return "" }

type hydratorStore struct {
	BlobStore
	getErr error
}

func (s hydratorStore) GetNamespace(context.Context, string) (*BlobNamespaceInfo, error) {
	return nil, s.getErr
}

func TestBlobHydratorMissingNamespaceIsNotFound(t *testing.T) {
	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[hydratorInput]("input", true),
		`{"arguments": {"ns": "ghost"}}`)
	store := hydratorStore{getErr: &bserrors.NotFoundError{NamespaceID: "ghost"}}

	_, err := blobHydrator(store)(hydratorMessage{input: input, name: "system:blobs:blob:list"})
	if err == nil {
		t.Fatal("expected an error for an unknown namespace")
	}
	var sysErr *common.SystemError
	if !errors.As(err, &sysErr) {
		t.Fatalf("error = %T, want *common.SystemError", err)
	}
	if sysErr.Code != "NOT_FOUND" {
		t.Errorf("code = %q, want NOT_FOUND", sysErr.Code)
	}
	if sysErr.Operation != "ResolveBlobNamespace" {
		t.Errorf("operation = %q, want ResolveBlobNamespace", sysErr.Operation)
	}
	if !errors.Is(err, store.getErr) {
		t.Error("mapped error should wrap the store error")
	}
}

func TestBlobHydratorMissingNamespaceArgumentIsValidation(t *testing.T) {
	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[hydratorInput]("input", true), `{}`)

	_, err := blobHydrator(hydratorStore{})(hydratorMessage{input: input, name: "system:blobs:blob:list"})
	if err == nil {
		t.Fatal("expected an error for a missing arguments.ns")
	}
	var sysErr *common.SystemError
	if !errors.As(err, &sysErr) {
		t.Fatalf("error = %T, want *common.SystemError", err)
	}
	if sysErr.Code != "VALIDATION_ERROR" {
		t.Errorf("code = %q, want VALIDATION_ERROR", sysErr.Code)
	}
}
