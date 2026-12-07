package youtube

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	"github.com/asaidimu/hestia/core/runtime/module"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
	"github.com/asaidimu/hestia/core/system/policies"
)

// Module exposes the YouTube importer as a first-class Hestia module: it
// builds the service during Setup, seeds the operation policies its messages
// need, and publishes them through Capabilities.
type Module struct {
	module.BaseModule
	svc *Service
}

// NewModule creates the module. Dependencies are resolved from the shared
// runtime container during Setup, exactly like the built-in features.
func NewModule() *Module { return &Module{} }

func (m *Module) Name() string { return "youtube" }

// Setup registers the importer's service in the shared container and seeds
// the policy bindings for its messages. System policies are already seeded by
// the system module, which runs before user modules.
func (m *Module) Setup(ctx context.Context, rt abstract.Container) error {
	cfg, err := abstract.Resolve[*runtime.Config](rt)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("youtube module setup")
	}
	persist, err := abstract.Resolve[base.Persistence](rt)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("youtube module setup")
	}
	blobs, err := abstract.Resolve[*blobutil.Service](rt)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("youtube module setup")
	}
	policyModel, err := abstract.Resolve[*policies.PolicyModel](rt)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("youtube module setup")
	}
	logger, _ := abstract.Resolve[*zap.Logger](rt)

	m.svc = New(persist, blobs, cfg.DataDir, logger)
	if err := abstract.RegisterInstance[*Service](rt, m.svc); err != nil {
		return common.SystemErrorFrom(err).WithOperation("youtube module setup")
	}

	if err := seedPolicies(ctx, policyModel); err != nil {
		return err
	}
	return nil
}

// Capabilities publishes the importer's messages after every module has
// registered its providers.
func (m *Module) Capabilities(rt abstract.Container) ([]abstract.Capability, error) {
	svc, err := abstract.Resolve[*Service](rt)
	if err != nil {
		return nil, common.SystemErrorFrom(err).WithOperation("youtube module capabilities")
	}
	return []abstract.Capability{{Name: "youtube", Messages: Registrations(svc)}}, nil
}

// Start warms the yt-dlp binary in the background. Downloading it must never
// block the window from appearing on first run, so failures are logged and
// retried on the first import.
func (m *Module) Start(_ context.Context) error {
	if m.svc != nil {
		go m.svc.Warmup()
	}
	return nil
}

// PolicyBindings maps each importer message to the rule that guards it.
func PolicyBindings() []policies.Binding {
	return []policies.Binding{
		{Name: messageCreate, RuleKey: "authenticated", Description: "Start a YouTube import"},
		{Name: messageGet, RuleKey: "authenticated", Description: "Read a YouTube import job"},
		{Name: messageList, RuleKey: "authenticated", Description: "List YouTube import jobs"},
		{Name: messageCancel, RuleKey: "authenticated", Description: "Cancel a YouTube import job"},
	}
}

func seedPolicies(ctx context.Context, policyModel *policies.PolicyModel) error {
	bindings := PolicyBindings()
	initial := make([]policies.Policy, 0, len(bindings))
	for _, binding := range bindings {
		rule := binding.RuleKey
		if rule == "" {
			rule = "root"
		}
		initial = append(initial, policies.Policy{
			Operation: binding.Name,
			Rule:      rule,
			Enabled:   true,
		})
	}
	if err := policies.SeedPolicies(ctx, policyModel, initial); err != nil {
		return common.SystemErrorFrom(err).WithOperation("seed youtube policies")
	}
	return nil
}
