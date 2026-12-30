package module

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
)

type BaseModule struct{}

func (BaseModule) Migrate(_ context.Context, _ base.Persistence) error { return nil }
func (BaseModule) Dependencies() []string                              { return nil }
func (BaseModule) Start(_ context.Context) error { return nil }
func (BaseModule) Stop(_ context.Context) error  { return nil }
func (BaseModule) Health(_ context.Context) any  { return nil }
