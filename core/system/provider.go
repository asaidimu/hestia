package system

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/persistence/collection"
	"github.com/asaidimu/go-iam/v2/iam"
	"github.com/asaidimu/updater"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	"github.com/asaidimu/hestia/core/runtime/notification"
	"github.com/asaidimu/hestia/core/runtime/ratestore"
	"github.com/asaidimu/hestia/core/runtime/scheduler"
	apikeysmodel "github.com/asaidimu/hestia/core/system/apikeys/model"
	auditmodel "github.com/asaidimu/hestia/core/system/audit/model"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
	notificationsmodel "github.com/asaidimu/hestia/core/system/notifications/model"
	"github.com/asaidimu/hestia/core/system/operations"
	"github.com/asaidimu/hestia/core/system/policies"
	policiesmodel "github.com/asaidimu/hestia/core/system/policies/model"
	"github.com/asaidimu/hestia/core/system/schedules"
	schedulesmodel "github.com/asaidimu/hestia/core/system/schedules/model"
	settingsmodel "github.com/asaidimu/hestia/core/system/settings/model"
	tenantsmodel "github.com/asaidimu/hestia/core/system/tenants/model"
	"github.com/asaidimu/hestia/core/system/updates"
	"github.com/asaidimu/hestia/core/system/users"
	"github.com/asaidimu/hestia/core/system/users/model"
	"github.com/asaidimu/hestia/core/system/workflows/registry"
	workflowsruntime "github.com/asaidimu/hestia/core/system/workflows/runtime"
)

// ProviderSet groups all feature models and runtime state that were
// previously fields on SystemModule.
type ProviderSet struct {
	Persist      base.Persistence
	Config       *runtime.Config
	Logger       *zap.Logger
	Bootstrapped bool

	Users         *model.SystemUsers
	APIKeys       *apikeysmodel.SystemAPIKeys
	Policies      *policies.PolicyModel
	OpModel       *policiesmodel.SystemOperationPolicys
	RuleModel     *policiesmodel.SystemIamRules
	Seed          *operations.SeedModel
	Audit         *auditmodel.SystemAuditLogs
	AuditBuffer   *runtime.AuditBuffer
	Tenants       *tenantsmodel.SystemTenants
	Settings      *settingsmodel.SystemSettingss
	Notifications *notificationsmodel.SystemNotificationss
	Schedules     *schedulesmodel.SystemScheduledMessagess

	UpdStore *updates.Store
	Updater  *updater.Updater
	Updates  *updates.UpdatesService
	UpdExe   string
	UpdData  string

	BlobSvc      *blobutil.Service
	RateStore    *ratestore.InMemoryStore
	Notifier     abstract.Notifier
	Scheduler    *scheduler.Scheduler
	SchedCancel  context.CancelFunc
	LiveSchedule *schedules.LiveSchedule
	AppURL       string
	CredProv     abstract.CredentialsProvider
	PolicyBridge *policies.PolicyStoreAdapter
	PermMgr      runtime.ReloadablePermissionManager
	AccessCtrl   iam.AccessController
	LiveRules    collection.LiveCollection[iam.FunctionRule]
	LivePolicies collection.LiveCollection[*policies.Policy]
	LiveUsers    collection.LiveCollection[*users.UserClaims]

	WorkflowsRuntime      *workflowsruntime.Runtime
	WorkflowTokenRegistry *registry.Registry
}

func NewProviderSet(persist base.Persistence, cfg *runtime.Config, logger *zap.Logger) *ProviderSet {
	return &ProviderSet{
		Persist: persist,
		Config:  cfg,
		Logger:  logger,
	}
}

// InitModels creates all persistence-backed models. The policies model pair is
// constructed later in initPolicyInfra, once the LiveRepositories exist — the
// generated ModelCollections are built OVER them so writes through PolicyModel
// stay coherent with the permission manager's live caches.
func (ps *ProviderSet) InitModels(ctx context.Context) error {
	systemUsers, err := model.InitSystemUsersModel(ps.Persist, ps.Logger)
	if err != nil {
		return fmt.Errorf("init system users model: %w", err)
	}
	ps.Users = systemUsers
	apiKeys, err := apikeysmodel.InitSystemAPIKeysModel(ps.Persist, ps.Logger)
	if err != nil {
		return fmt.Errorf("init system api keys model: %w", err)
	}
	ps.APIKeys = apiKeys
	ps.Seed = operations.NewSeedModel(ps.Persist)
	auditModel, err := auditmodel.InitSystemAuditLogsModel(ps.Persist, ps.Logger)
	if err != nil {
		return fmt.Errorf("init system audit logs model: %w", err)
	}
	ps.Audit = auditModel
	// S-15: construct the audit buffer eagerly. The previous lazy init
	// in AuditDispatcher.Buffer() raced concurrent first requests into
	// competing buffers/flush loops, and because the dispatcher chain is
	// built from Wrap() clones, nobody held the instance that would ever
	// flush it. One shared buffer lives here and Sync()/Close() happen
	// from SystemModule.Stop.
	ps.AuditBuffer = runtime.NewAuditBuffer(ps.Audit, ps.Logger)
	tenantsModel, err := tenantsmodel.InitSystemTenantsModel(ps.Persist, ps.Logger)
	if err != nil {
		return fmt.Errorf("init system tenants model: %w", err)
	}
	ps.Tenants = tenantsModel
	settingsModel, err := settingsmodel.InitSystemSettingssModel(ps.Persist, ps.Logger)
	if err != nil {
		return fmt.Errorf("init system settings model: %w", err)
	}
	ps.Settings = settingsModel

	notifsModel, err := notificationsmodel.InitSystemNotificationssModel(ps.Persist, ps.Logger)
	if err != nil {
		return fmt.Errorf("init system notifications model: %w", err)
	}
	ps.Notifications = notifsModel
	schedulesModel, err := schedulesmodel.InitSystemScheduledMessagessModel(ps.Persist, ps.Logger)
	if err != nil {
		return fmt.Errorf("init system scheduled messages model: %w", err)
	}
	ps.Schedules = schedulesModel

	schedCtx, schedCancel := context.WithCancel(context.Background())
	ps.SchedCancel = schedCancel
	ps.Scheduler = scheduler.New(schedCtx, ps.Logger)

	resolver := notification.NewSettingsResolver(ps.Persist)

	ps.Notifier = notification.New(resolver)
	ps.Notifier.RegisterChannel(notification.NewInAppChannel(ps.Persist, resolver))
	if cfg := ps.Config.Mailer; cfg.SMTPHost != "" {
		m, err := runtime.NewMailer(cfg)
		if err != nil {
			return fmt.Errorf("init mailer: %w", err)
		}
		ps.Notifier.RegisterChannel(notification.NewEmailChannel(m, resolver))
	}
	ps.AppURL = ps.Config.AppURL

	if err := ps.initUpdates(ctx); err != nil {
		return err
	}

	// Secure workflow runtime holder (spec §3.1). The holder builds the
	// durable action log, the per-run state collection, and the Hermes
	// runtime itself. Hermes' Recover runs inside NewWorkflowRuntime — the
	// action log is scanned here, so Recover-staged pauses exist from this
	// moment on and are bound later, when SystemModule.Start re-registers
	// the persisted definitions (first-match by pipeline ID). The scheduler
	// shim lives in the holder package; Hestia's scheduler is owned by
	// SystemModule.Stop, so the shim deliberately does not stop it.
	wfCfg := workflowsruntime.Config{
		DefinitionPolicy:     ps.Config.Workflows.DefinitionPolicy,
		StoreGrace:           ps.Config.Workflows.StoreGrace,
		RunHistoryTTL:        ps.Config.Workflows.RunHistoryTTL,
		MaxLogAge:            ps.Config.Workflows.MaxLogAge,
		EventTTL:             ps.Config.Workflows.EventTTL,
		MaxStateBytes:        ps.Config.Workflows.MaxStateBytes,
		MaxActiveRuns:        ps.Config.Workflows.MaxActiveRuns,
		DisableFoldSnapshots: ps.Config.Workflows.DisableFoldSnapshots,
	}
	holder, err := workflowsruntime.New(ctx, wfCfg, workflowsruntime.Deps{
		Persist:   ps.Persist,
		Logger:    ps.Logger,
		Scheduler: ps.Scheduler,
	})
	if err != nil {
		return err
	}
	ps.WorkflowsRuntime = holder

	// Capability-token registry (spec §3.3): platform-owned token→resource
	// mapping with settings-backed hot reload. Tokens live in the settings
	// store under workflow.token.<name> as JSON overrides; Reload re-reads
	// them without a restart.
	reg := registry.New()
	settings := ps.Settings
	reg.SetSource(func(ctx context.Context) (map[string]registry.Resource, error) {
		if settings == nil {
			return map[string]registry.Resource{}, nil
		}
		all, err := settings.All(ctx, "")
		if err != nil {
			return nil, err
		}
		out := map[string]registry.Resource{}
		for key, raw := range all {
			if !strings.HasPrefix(key, registry.SettingsKeyPrefix) {
				continue
			}
			token := strings.TrimPrefix(key, registry.SettingsKeyPrefix)
			res, err := registry.ParseSettingsOverride(raw)
			if err != nil {
				ps.Logger.Warn("skip malformed capability token override", zap.String("key", key), zap.Error(err))
				continue
			}
			out[token] = res
		}
		return out, nil
	})
	ps.WorkflowTokenRegistry = reg

	return nil
}

// initUpdates wires the self-update service when SelfUpdate is configured:
// builds the updater over the resolved provider, persists to the settings
// collection, reconciles any pre-boot swap remnants, registers the scheduled
// check, and exposes the service for registration.
func (ps *ProviderSet) initUpdates(ctx context.Context) error {
	cfg := ps.Config.SelfUpdate
	if cfg == nil {
		return nil
	}
	dataDir := cfg.DataDir
	if dataDir == "" {
		dataDir = ps.Config.DataDir
	}
	exe := cfg.ExecutablePath
	if exe == "" {
		var err error
		exe, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable: %w", err)
		}
	}
	store := updates.NewStore(ps.Settings)
	u, err := updater.New(cfg.Provider, updater.Config{
		Version:          ps.Config.Version,
		DataDir:          dataDir,
		ExecutablePath:   exe,
		ForwardArguments: cfg.ForwardArguments,
		Store:            store,
	})
	if err != nil {
		return fmt.Errorf("init updater: %w", err)
	}
	ps.Updater = u
	ps.UpdStore = store
	ps.UpdExe = exe
	ps.UpdData = dataDir
	if err := ps.UpdStore.Reconcile(ctx, ps.Config.Version); err != nil {
		ps.Logger.Warn("updates: reconcile pending update failed", zap.Error(err))
	}
	ps.Updates = updates.NewServiceFromDeps(
		ps.Updater,
		ps.UpdStore,
		ps.Notifier,
		ps.Users,
		ps.Logger,
		ps.AppURL,
		ps.Config.Mailer.SMTPHost != "",
		cfg.AutoApply,
		ps.Config.Version,
		cfg.SystemdMode,
		exe,
		dataDir,
	)
	schedule := cfg.CheckSchedule
	if schedule == "" {
		schedule = "@daily"
	}
	ps.Scheduler.Register("updates:check", schedule, func(ctx context.Context) error {
		return ps.Updates.RunScheduledCheck(runtimecontext.SystemContext(ctx))
	})
	return nil
}

// CollectRegistrations returns the generated service registrations so they are
// visible to documentation and the docs/list handler. Streaming ops included:
// every feature registers via the generated services.go collector.
func (ps *ProviderSet) CollectRegistrations(svcRegs []abstract.MessageRegistration) []abstract.MessageRegistration {
	return svcRegs
}
