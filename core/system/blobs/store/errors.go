package store

import (
	"errors"

	bserrors "github.com/asaidimu/blobs/errors"
	"github.com/asaidimu/blobs/staging"
	"github.com/asaidimu/go-anansi/v8/core/common"

	"github.com/asaidimu/hestia/core/runtime"
)

// MapError is the single error mapper for blob namespaces, blobs, resumable
// staging, and the namespaced hydrator. Keeping it here (rather than in the
// blobs service package) lets the hydrator use it without an import cycle.
//
// Codes surfaced to clients:
//
//	NOT_FOUND          missing namespace, key, or upload session
//	ALREADY_EXISTS     existing namespace or key
//	VALIDATION_ERROR   malformed id/key, staging size/alignment/checksum
//	QUOTA_EXCEEDED     namespace quota would be exceeded
//	CORRUPTION         physical integrity failure
//	BLOBS_INTERNAL     anything else (cause retained for logs)
func MapError(err error) error {
	if err == nil {
		return nil
	}

	// Preserve an already-classified error (handlers and dispatchers attach
	// SystemError chains before calling back into the store).
	var systemErr *common.SystemError
	if errors.As(err, &systemErr) {
		return err
	}

	// Resumable staging failures: a stale session is NOT_FOUND; every
	// request-shape failure is VALIDATION_ERROR, matching handler validation.
	switch {
	case errors.Is(err, staging.ErrSessionNotFound),
		errors.Is(err, staging.ErrInvalidSessionID):
		return runtime.ErrNotFound.WithCause(err)
	case errors.Is(err, staging.ErrSizeMismatch),
		errors.Is(err, staging.ErrIncompleteUpload),
		errors.Is(err, staging.ErrBlockAlignment),
		errors.Is(err, staging.ErrPieceCountMismatch),
		errors.Is(err, staging.ErrPieceHashMismatch),
		errors.Is(err, staging.ErrChecksumMismatch):
		return common.NewSystemError("VALIDATION_ERROR", err.Error()).WithCause(err)
	}

	var notFound *bserrors.NotFoundError
	if errors.As(err, &notFound) {
		return runtime.ErrNotFound.WithCause(err)
	}
	var alreadyExists *bserrors.AlreadyExistsError
	if errors.As(err, &alreadyExists) {
		return runtime.ErrAlreadyExists.WithCause(err)
	}
	var keyExists *KeyAlreadyExistsError
	if errors.As(err, &keyExists) {
		return runtime.ErrAlreadyExists.WithCause(err)
	}
	var invalidKey *bserrors.InvalidKeyError
	if errors.As(err, &invalidKey) {
		return common.NewSystemError("VALIDATION_ERROR", invalidKey.Error()).WithCause(err)
	}
	var invalidNamespace *bserrors.InvalidNamespaceIDError
	if errors.As(err, &invalidNamespace) {
		return common.NewSystemError("VALIDATION_ERROR", invalidNamespace.Error()).WithCause(err)
	}
	var quota *bserrors.QuotaExceededError
	if errors.As(err, &quota) {
		return common.NewSystemError("QUOTA_EXCEEDED", quota.Error()).WithCause(err)
	}
	var corruption *bserrors.CorruptionError
	if errors.As(err, &corruption) {
		return common.NewSystemError("CORRUPTION", corruption.Error()).WithCause(err)
	}

	return common.NewSystemError("BLOBS_INTERNAL", "blob operation failed").WithCause(err)
}
