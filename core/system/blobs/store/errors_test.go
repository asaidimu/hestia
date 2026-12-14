package store

import (
	"errors"
	"io"
	"testing"

	bserrors "github.com/asaidimu/blobs/errors"
	"github.com/asaidimu/blobs/staging"
	"github.com/asaidimu/go-anansi/v8/core/common"

	"github.com/asaidimu/hestia/core/runtime"
)

func TestMapError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code string
	}{
		{name: "nil", err: nil, code: ""},
		{name: "namespace missing", err: &bserrors.NotFoundError{NamespaceID: "ns"}, code: "NOT_FOUND"},
		{name: "key missing", err: &bserrors.NotFoundError{NamespaceID: "ns", Key: "k"}, code: "NOT_FOUND"},
		{name: "namespace exists", err: &bserrors.AlreadyExistsError{NamespaceID: "ns"}, code: "ALREADY_EXISTS"},
		{name: "key exists", err: &KeyAlreadyExistsError{NamespaceID: "ns", Key: "k"}, code: "ALREADY_EXISTS"},
		{name: "invalid key", err: &bserrors.InvalidKeyError{Key: "k", Reason: "bad"}, code: "VALIDATION_ERROR"},
		{name: "invalid namespace", err: &bserrors.InvalidNamespaceIDError{ID: "BAD", Reason: "bad"}, code: "VALIDATION_ERROR"},
		{name: "quota", err: &bserrors.QuotaExceededError{NamespaceID: "ns", Dimension: "bytes", Limit: 10, Requested: 20}, code: "QUOTA_EXCEEDED"},
		{name: "corruption", err: &bserrors.CorruptionError{SegmentID: "s", Detail: "bad"}, code: "CORRUPTION"},
		{name: "staging missing", err: staging.ErrSessionNotFound, code: "NOT_FOUND"},
		{name: "staging invalid session", err: staging.ErrInvalidSessionID, code: "NOT_FOUND"},
		{name: "staging size", err: staging.ErrSizeMismatch, code: "VALIDATION_ERROR"},
		{name: "staging incomplete", err: staging.ErrIncompleteUpload, code: "VALIDATION_ERROR"},
		{name: "staging alignment", err: staging.ErrBlockAlignment, code: "VALIDATION_ERROR"},
		{name: "unknown", err: io.EOF, code: "BLOBS_INTERNAL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MapError(tt.err)
			if tt.code == "" {
				if got != nil {
					t.Fatalf("MapError(nil) = %v, want nil", got)
				}
				return
			}
			var sysErr *common.SystemError
			if !errors.As(got, &sysErr) {
				t.Fatalf("MapError returned %T, want *common.SystemError", got)
			}
			if sysErr.Code != tt.code {
				t.Errorf("code = %q, want %q", sysErr.Code, tt.code)
			}
			if !errors.Is(got, tt.err) {
				t.Errorf("mapped error should wrap the cause %v, got %v", tt.err, got)
			}
		})
	}
}

func TestMapErrorPreservesSystemError(t *testing.T) {
	original := runtime.ErrNotFound.WithOperation("HeadBlob").WithPath("k")
	mapped := MapError(original)
	var sysErr *common.SystemError
	if !errors.As(mapped, &sysErr) {
		t.Fatalf("MapError returned %T", mapped)
	}
	if sysErr.Operation != "HeadBlob" {
		t.Errorf("operation = %q, want HeadBlob", sysErr.Operation)
	}
}
