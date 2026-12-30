package results

import (
	"context"

	"github.com/asaidimu/hestia/core/abstract"
)

type Input struct {
	ID string `input:"arguments.id"`
}

type Output struct {
	ID string
}

type RawResultService struct{}

// Create returns a document from its signature.
//
// @hestia.register(name="system:results:item:create", intent="create", rule="root")
func (s *RawResultService) Create(ctx context.Context, msg abstract.Message, input *Input) (*Output, error) {
	return nil, nil
}

// List returns documents from its signature.
//
// @hestia.register(name="system:results:item:list", intent="query", rule="root")
func (s *RawResultService) List(ctx context.Context, msg abstract.Message, input *Input) ([]*Output, error) {
	return nil, nil
}

// Page returns an abstract page.
//
// @hestia.register(name="system:results:item:page", intent="query", rule="root")
func (s *RawResultService) Page(ctx context.Context, msg abstract.Message, input *Input) (*abstract.Page, error) {
	return nil, nil
}

// Blob returns an abstract blob.
//
// @hestia.register(name="system:results:blob:get", intent="read", rule="root")
func (s *RawResultService) Blob(ctx context.Context, msg abstract.Message, input *Input) (*abstract.Blob, error) {
	return nil, nil
}

// Raw returns a raw result with no declared output.
//
// @hestia.register(name="system:results:raw:get", intent="read", rule="root")
func (s *RawResultService) Raw(ctx context.Context, msg abstract.Message, input *Input) (*abstract.Result, error) {
	return nil, nil
}

// RawStream returns a raw result with stream intent.
//
// @hestia.register(name="system:results:raw:watch", intent="stream", rule="root")
func (s *RawResultService) RawStream(ctx context.Context, msg abstract.Message, input *Input) (*abstract.Result, error) {
	return nil, nil
}

// RawOutput returns a raw result that declares an output schema.
//
// @hestia.register(name="system:results:raw:document", intent="read", rule="root", output="Output")
func (s *RawResultService) RawOutput(ctx context.Context, msg abstract.Message, input *Input) (*abstract.Result, error) {
	return nil, nil
}

// Explicit overrides the signature-derived result kind.
//
// @hestia.register(name="system:results:explicit:list", intent="query", rule="root", output="Output", result="documents")
func (s *RawResultService) Explicit(ctx context.Context, msg abstract.Message, input *Input) (*abstract.Result, error) {
	return nil, nil
}
