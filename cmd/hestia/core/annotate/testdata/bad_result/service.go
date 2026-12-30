package badresult

import (
	"context"

	"github.com/asaidimu/hestia/core/abstract"
)

type Input struct{}

type BadResultService struct{}

// @hestia.register(name="system:bad:item:get", intent="read", rule="root", result="streaming")
func (s *BadResultService) Get(ctx context.Context, msg abstract.Message, input *Input) error {
	return nil
}
