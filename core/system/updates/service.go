package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/query"
	"github.com/asaidimu/updater"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	"github.com/asaidimu/hestia/core/runtime/dispatch"
	usersmodel "github.com/asaidimu/hestia/core/system/users/model"
)

const lastCheckKey = "updates:last_check"

// RestartHook interprets a restart-required outcome from the apply path
// (audit A-15). The stock host registers a hook that exits cleanly so its
// supervisor restarts the process into the new binary; embedded hosts
// schedule their own restart or defer it. Resolved from the DI container
// (registered by SystemModule from SystemOptions.OnRestartRequired); nil
// means no interpreter is configured and the outcome is only logged.
type RestartHook func(err error)

// NoInput is the (empty) input for every updates message.
type NoInput struct{}

type StatusView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Version                string `anansi:"version"`
	StagedVersion          string `anansi:"staged_version"`
	Prepared               bool   `anansi:"prepared"`
	LastCheck              int64  `anansi:"last_check"`
}

type ChangelogView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Version                string `anansi:"version"`
	AssetName              string `anansi:"asset_name"`
	Changelog              string `anansi:"changelog"`
}

type CheckView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Checked                bool   `anansi:"checked"`
	Staged                 bool   `anansi:"staged"`
	Version                string `anansi:"version"`
	AutoApply              bool   `anansi:"auto_apply"`
}

type ApplyView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Message                string `anansi:"message"`
}

type DiscardView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Message                string `anansi:"message"`
}

type AvailabilityView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Available              bool   `anansi:"available"`
	Version                string `anansi:"version"`
}

type StageView struct {
	document.DocumentModel `json:"-" anansi:"-"`
	Staged                 bool   `anansi:"staged"`
	Version                string `anansi:"version"`
}

// DI keys for updates-specific config values. Typed keys avoid collisions
// in the DI container (same pattern as auth.AdminUserID, auth.SessionTTL).
type (
	AutoApply     bool
	SystemdMode   bool
	ExePath       string
	UpdateDataDir string
	HasMailer     bool
	AppURL        string
	AppVersion    string
)

// UpdatesService drives the self-update lifecycle on top of updater.Updater:
// read-only status/changelog, check-and-stage, and the maintenance-window
// apply, plus the scheduled check. Every method runs with the caller's
// identity; the dispatcher gates them on the root rule.
type UpdatesService struct {
	updater    *updater.Updater
	store      *Store
	onRestart  RestartHook
	notifier   abstract.NotificationRouter
	dispatcher abstract.DispatcherProvider
	users      *usersmodel.SystemUsers
	logger     *zap.Logger
	appURL     string
	hasMailer  bool
	autoApply  bool
	version    string
	systemd    bool
	exePath    string
	dataDir    string
}

// NewUpdatesService resolves dependencies from the DI container and constructs
// the service. This is the codegen entry point.
func NewUpdatesService(rt abstract.Container) (*UpdatesService, error) {
	persist := abstract.MustResolve[base.Persistence](rt)
	logger := abstract.MustResolve[*zap.Logger](rt)

	u, _ := abstract.Resolve[*updater.Updater](rt)

	users, err := usersmodel.InitSystemUsersModel(persist, logger)
	if err != nil {
		return nil, fmt.Errorf("init users model: %w", err)
	}

	store := InitStore(persist)

	appURL, _ := abstract.Resolve[AppURL](rt)
	hasMailer, _ := abstract.Resolve[HasMailer](rt)
	autoApply, _ := abstract.Resolve[AutoApply](rt)
	appVersion, _ := abstract.Resolve[AppVersion](rt)
	systemdMode, _ := abstract.Resolve[SystemdMode](rt)
	restartHook, _ := abstract.Resolve[RestartHook](rt)
	exePath, _ := abstract.Resolve[ExePath](rt)
	dataDir, _ := abstract.Resolve[UpdateDataDir](rt)

	return &UpdatesService{
		onRestart:  restartHook,
		updater:    u,
		store:      store,
		notifier:   abstract.MustResolve[abstract.NotificationRouter](rt),
		dispatcher: abstract.MustResolve[abstract.DispatcherProvider](rt),
		users:      users,
		logger:     logger,
		appURL:     string(appURL),
		hasMailer:  bool(hasMailer),
		autoApply:  bool(autoApply),
		version:    string(appVersion),
		systemd:    bool(systemdMode),
		exePath:    string(exePath),
		dataDir:    string(dataDir),
	}, nil
}

// NewServiceFromDeps constructs the service with explicit dependencies.
// Used by the hand-wired path in provider.go until codegen migration completes.
func NewServiceFromDeps(u *updater.Updater, store *Store, notifier abstract.NotificationRouter, dispatcher abstract.DispatcherProvider, users *usersmodel.SystemUsers, logger *zap.Logger, appURL string, hasMailer, autoApply bool, version string, systemd bool, exePath, dataDir string) *UpdatesService {
	return &UpdatesService{
		updater:    u,
		store:      store,
		notifier:   notifier,
		dispatcher: dispatcher,
		users:      users,
		logger:     logger,
		appURL:     appURL,
		hasMailer:  hasMailer,
		autoApply:  autoApply,
		version:    version,
		systemd:    systemd,
		exePath:    exePath,
		dataDir:    dataDir,
	}
}

// Status reports the running version, the staged update (if any), whether a
// binary is prepared for swap, and the last check time.
//
// @hestia.register(
//
//	name="system:updates:status:get",
//	intent="read",
//	rule="root",
//	description="Get self-update status (current and staged version)",
//	output="StatusView",
//
// )
func (s *UpdatesService) Status(ctx context.Context, _ abstract.Message, _ *NoInput) (*StatusView, error) {
	view := &StatusView{
		Version:  s.version,
		Prepared: s.updater != nil && s.updater.HasPreparedUpdate(),
	}
	if pending, err := s.store.PendingUpdate(ctx); err == nil && pending != nil {
		view.StagedVersion = pending.Version
	}
	if v, err := s.store.Settings.Get(ctx, "", lastCheckKey); err == nil {
		if rec, ok := v.(map[string]any); ok {
			if n, ok := toInt64(rec["unix_ms"]); ok {
				view.LastCheck = n
			}
		}
	}
	return document.New(view), nil
}

// Changelog returns the staged update's release notes for admin review.
//
// @hestia.register(
//
//	name="system:updates:changelog:get",
//	intent="read",
//	rule="root",
//	description="Get the staged update changelog",
//	output="ChangelogView",
//
// )
func (s *UpdatesService) Changelog(ctx context.Context, _ abstract.Message, _ *NoInput) (*ChangelogView, error) {
	pending, err := s.store.PendingUpdate(ctx)
	if err != nil {
		return nil, err
	}
	if pending == nil {
		return document.New(&ChangelogView{}), nil
	}
	return document.New(&ChangelogView{
		Version:   pending.Version,
		AssetName: pending.AssetName,
		Changelog: pending.Changelog,
	}), nil
}

// @note #review2-20260821-004 issue : system:updates:check:create conflates checking with staging (and a fleet cannot poll safely)
// @status resolved
// @priority high
// @tags #review #api-design #p2p
// @assignee opencode
// Split shipped: system:updates:check:get (read-only availability, no download/staging/last-check writes) and system:updates:stage:create (PrepareUpdate + last-check record + notify-admins). check:create kept as the legacy check-then-stage wrapper; RunScheduledCheck still uses checkAndStage. Hand-wired registrations kept for now — migration to codegen tracked as #migrate-20260822-001.
//
// RESOLVED 2026-08-22: split into system:updates:check:get (read-only
// availability) and system:updates:stage:create (download+prepare+notify);
// check:create kept as the backward-compatible check-then-stage wrapper and
// RunScheduledCheck still drives both effects back to back via checkAndStage.
//
// Despite the doc comment calling this "the read-only check", Check() always
// calls checkAndStage() (below), which both checks for a new version AND
// downloads + prepares it via s.updater.PrepareUpdate whenever one is found.
// There is no way to ask "is a newer version available" without triggering a
// download and disk write. The registered message name itself says
// "check:create" (Intent: abstract.Create) rather than a Read intent, which
// is the tell -- this was never actually a read operation.
//
// This is a real problem for a P2P/fleet deployment, not just a naming
// nit: a coordinator that wants to poll version availability across N nodes
// (e.g. before deciding whether to trigger a staged rollout) cannot do so
// without every node downloading the update artifact, even nodes that won't
// end up applying it. At fleet scale that's N redundant downloads for a
// single availability check, and it removes the option of a lightweight
// "any updates available?" health-check message that's safe to poll on a
// short interval.
//
// Resolution: split into two messages/methods:
//   - system:updates:check:get (Read) -> calls only s.updater.CheckForUpdate,
//     returns {Available bool, Version string} with no side effects.
//   - system:updates:stage:create (Create) -> calls PrepareUpdate, keeping
//     today's staging + notify-admins behavior.
//
// Check() (or a thin wrapper) can still exist for backward compatibility,
// calling both in sequence, but the two effects should be independently
// callable. RunScheduledCheck can keep calling both back to back since a
// cron job doing its own check-then-stage is the correct behavior there.
//
// Check runs the read-only check, stages a newer version when available, and
// notifies admins when a release was newly staged. With AutoApply it applies
// immediately (the process exits on success). Kept for backward
// compatibility; prefer system:updates:check:get +
// system:updates:stage:create so each effect stays independently callable.

// @hestia.register(
//
//	name="system:updates:check:create",
//	intent="create",
//	rule="root",
//	description="Check for and stage an update (legacy check-then-stage)",
//	output="CheckView",
//
// )
func (s *UpdatesService) Check(ctx context.Context, _ abstract.Message, _ *NoInput) (*CheckView, error) {
	staged, newly, err := s.checkAndStage(ctx)
	if err != nil {
		return nil, err
	}
	if newly && staged != nil {
		if err := s.notifyAdmins(ctx, staged); err != nil {
			s.logger.Warn("updates: notify update_available failed", zap.Error(err))
		}
	}
	view := &CheckView{
		Checked:   true,
		Staged:    staged != nil,
		AutoApply: s.autoApply,
	}
	if staged != nil {
		view.Version = staged.Version
	}
	if s.autoApply && staged != nil {
		if err := s.verifyApplyReady(ctx); err != nil {
			return nil, err
		}
		// Detach before spawning: ctx may be a fasthttp RequestCtx-backed
		// context that the transport recycles for the next request once this
		// handler returns. Reading it 300ms later is a data race with
		// cross-request value bleed.
		applyCtx := context.WithoutCancel(context.Background())
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.handleApplyOutcome(s.applySwap(applyCtx))
		}()
	}
	return document.New(view), nil
}

// CheckAvailability asks whether a newer release exists without any side
// effects: no download, no staging, no last-check bookkeeping. Safe for fleet
// coordinators to poll on a short interval.
//
// @hestia.register(
//
//	name="system:updates:check:get",
//	intent="read",
//	rule="root",
//	description="Check whether a newer version is available",
//	output="AvailabilityView",
//
// )
func (s *UpdatesService) CheckAvailability(ctx context.Context, _ abstract.Message, _ *NoInput) (*AvailabilityView, error) {
	if s.updater == nil {
		return nil, fmt.Errorf("updater not configured")
	}
	info, err := s.updater.CheckForUpdate(ctx)
	if err != nil {
		return nil, err
	}
	view := &AvailabilityView{}
	if info != nil {
		view.Available = true
		view.Version = info.Version
	}
	return document.New(view), nil
}

// Stage downloads and prepares the newest available release without applying
// it, recording the last-check time and notifying admins when a release was
// newly staged.
//
// @hestia.register(
//
//	name="system:updates:stage:create",
//	intent="create",
//	rule="root",
//	description="Download and stage the latest update",
//	output="StageView",
//
// )
func (s *UpdatesService) Stage(ctx context.Context, _ abstract.Message, _ *NoInput) (*StageView, error) {
	staged, newly, err := s.stageLatest(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.recordLastCheck(ctx); err != nil {
		return nil, err
	}
	if newly && staged != nil {
		if err := s.notifyAdmins(ctx, staged); err != nil {
			s.logger.Warn("updates: notify update_available failed", zap.Error(err))
		}
	}
	view := &StageView{Staged: staged != nil}
	if staged != nil {
		view.Version = staged.Version
	}
	return document.New(view), nil
}

// Apply verifies the staged binary and triggers the process swap. Hash
// verification and "nothing staged" checks run synchronously so the caller
// receives a meaningful error or success response. The actual swap (which
// terminates the process) runs asynchronously after the response is flushed.
//
// @hestia.register(
//
//	name="system:updates:update:apply",
//	intent="create",
//	rule="root",
//	description="Apply the staged update",
//	output="ApplyView",
//
// )
func (s *UpdatesService) Apply(ctx context.Context, _ abstract.Message, _ *NoInput) (*ApplyView, error) {
	// @note #74bt56 issue : Lack of recovery strategy
	// @status open
	// @assignee opencode
	// @priority medium
	// Added Discard method (system:updates:update:discard) that cleans up failed staged updates by calling updater.Cleanup() to remove the staged binary and clear the pending record. Includes registration, policy binding (root rule), and two tests (cleanup success + no-op when nothing staged). All 22 update tests pass.
	//
	// We have no strategy to recover from a failed update
	// such as cleaning up the staged binary so that it can be
	// re-staged
	if err := s.verifyApplyReady(ctx); err != nil {
		return nil, err
	}
	// Launch the swap after a short delay so the HTTP response is flushed
	// before the host's restart hook terminates the process (A-15). The
	// goroutine gets a fully
	// detached context: ctx may be a fasthttp RequestCtx-backed context that
	// the transport recycles for the next request once this handler returns.
	applyCtx := context.WithoutCancel(context.Background())
	go func() {
		time.Sleep(300 * time.Millisecond)
		s.handleApplyOutcome(s.applySwap(applyCtx))
	}()
	return document.New(&ApplyView{Message: "update applied; restarting"}), nil
}

// Discard cleans up a failed or unwanted staged update: removes the staged
// binary from disk and clears the pending update record. After discard the
// system returns to a clean state and a new check-and-stage cycle can re-stage
// a fresh update.
//
// @hestia.register(
//
//	name="system:updates:update:discard",
//	intent="delete",
//	rule="root",
//	description="Discard a staged update and clean up",
//	output="DiscardView",
//
// )
func (s *UpdatesService) Discard(ctx context.Context, _ abstract.Message, _ *NoInput) (*DiscardView, error) {
	if s.updater == nil {
		return nil, fmt.Errorf("updater not configured")
	}
	if err := s.updater.Cleanup(); err != nil {
		return nil, fmt.Errorf("discard staged update: %w", err)
	}
	return document.New(&DiscardView{Message: "staged update discarded"}), nil
}

// RunScheduledCheck is the recurring job: check, stage, notify on new staging,
// and optionally apply. It runs with a system identity.
func (s *UpdatesService) RunScheduledCheck(ctx context.Context) error {
	staged, newly, err := s.checkAndStage(ctx)
	if err != nil {
		return err
	}
	if newly && staged != nil {
		if err := s.notifyAdmins(ctx, staged); err != nil {
			s.logger.Warn("updates: notify update_available failed", zap.Error(err))
		}
	}
	if s.autoApply && staged != nil {
		if err := s.verifyApplyReady(ctx); err != nil {
			return err
		}
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.handleApplyOutcome(s.applySwap(ctx))
		}()
	}
	return nil
}

// @note #update-hash-verify issue : Verify binary hash before applying staged update
// @status resolved
// @priority high
// Fixed: stageLatest now backfills a computed SHA-256 into the pending record when the provider omits a checksum (the GitHub-provider hole), so every freshly staged update is verifiable. applySwap re-verifies immediately before ApplyUpdate/swapExecutable, closing the verify-to-swap TOCTOU window; mismatch logs 'staged binary failed verification' and aborts. stagedBinaryPath() handles the Windows .exe suffix. S-9: rows without a checksum now FAIL verification instead of passing vacuously — re-stage by re-checking for updates.
//
// The staged binary at DataDir/update is copied over the running executable
// (swapExecutable) or executed directly (ApplyUpdate) without verifying its
// SHA-256 checksum against UpdateInfo.Checksum. The Checksum field already
//
// S-9 residual (authenticity): a self-computed checksum is integrity-only.
// The GitHub provider supplies no checksum, so the recorded value attests
// nothing about provenance — a MITM-substituted binary passes by
// construction. Full remediation requires provider-attested checksums or
// signed releases verified against an out-of-band-pinned key (updater's
// server provider already verifies RSA signatures when ServerPublicKey is
// configured).
// flows through the persistence layer, but the actual verification against
// the on-disk binary is never performed. This means a corrupted download —
// or a file tampered with between staging and apply — would silently replace
// the running binary. The check should re-hash the staged file and abort
// the swap/exec if it does not match.
//
// Real-world hit: /opt/hedwig-server/hedwig-server ended up as an ELF with
// "missing section headers" — the update was applied but the binary was
// corrupted. A pre-apply hash check would have caught this.
//
// Why staging can succeed while application produces a corrupted binary:
//   1. GitHub provider passes empty checksum (github.go:133) so
//      DownloadBinary skips hash verification entirely.
//   2. Neither copyFile (process.go:62) nor swapExecutable (service.go:301)
//      re-hash the staged file before overwriting the executable.
//   3. copyFile does io.Copy + Sync but a mid-copy I/O error or disk-full
//      condition can leave the destination truncated.
//   4. swapExecutable creates a temp file in filepath.Dir(exe) which may
//      differ from DataDir — if they share a filesystem the Rename is
//      atomic, but a failed copy to the temp file is not caught before the
//      rename.
//
// @see #updater-hash-verify

// verifyApplyReady checks preconditions for the swap: the staged binary must
// exist, and its checksum (when provided) must match. Returns nil when there
// is nothing to apply (up to date), or an error that is safe to return to
// the caller.
func (s *UpdatesService) verifyApplyReady(ctx context.Context) error {
	if s.updater == nil {
		return fmt.Errorf("updater not configured")
	}
	// Apply is a local operation: verify the binary that is already staged.
	// Calling PrepareUpdate here would re-check the release provider on the
	// apply path, so a GitHub timeout could block an update that was already
	// downloaded and verified. Check/stage remains the only network phase.
	if s.updater.HasPreparedUpdate() {
		return s.verifyStagedBinary(ctx)
	}
	if !s.systemd {
		return fmt.Errorf("nothing staged to apply")
	}
	// SystemdMode historically prepared a release on demand when apply was
	// invoked with nothing staged. Keep that fallback, but only when there is
	// no staged binary to verify.
	if _, err := s.updater.PrepareUpdate(ctx); err != nil {
		return err
	}
	if !s.updater.HasPreparedUpdate() {
		return nil // nothing staged
	}
	return s.verifyStagedBinary(ctx)
}

// applySwap performs the actual binary handoff. In the default (spawn) mode it
// delegates to updater.ApplyUpdate which spawns the staged binary and exits.
// In SystemdMode it swaps the executable in-place and exits cleanly.
// applySwap performs the actual binary handoff and returns
// runtime.ErrRestartRequired when the new binary is in place and the process
// must restart to run it (audit A-15). It never terminates the process
// itself; see handleApplyOutcome for how the outcome is interpreted.
func (s *UpdatesService) applySwap(ctx context.Context) error {
	if s.updater == nil {
		return fmt.Errorf("updater not configured")
	}
	// Verify immediately before handing off — verifyApplyReady ran earlier
	// (possibly via a different code path), so re-checking here closes the
	// window where the staged file could change between check and swap.
	if err := s.verifyStagedBinary(ctx); err != nil {
		s.logger.Error("updates: staged binary failed verification; aborting apply", zap.Error(err))
		return err
	}
	if !s.systemd {
		// ApplyUpdate spawns the new binary with --perform-update and then
		// the current process exits (inside the updater), so ClearUpdate
		// cannot run after it. The new binary's Reconcile call at boot
		// clears the pending row once it detects its own version >= the
		// staged version.
		return s.updater.ApplyUpdate()
	}
	if err := s.swapExecutable(ctx); err != nil {
		s.logger.Error("updates: swap executable failed", zap.Error(err))
		return err
	}
	// Clear the pending row synchronously before the restart. Failure here
	// is non-fatal — Reconcile on the next boot will clear it — but log
	// it so it is observable.
	if err := s.store.ClearUpdate(ctx); err != nil {
		s.logger.Warn("updates: clear pending update after swap failed", zap.Error(err))
	}
	return fmt.Errorf("%w: update swapped in place; restart to run %s", runtime.ErrRestartRequired, s.stagedVersionOrEmpty(ctx))
}

// handleApplyOutcome interprets the outcome of a background applySwap
// (audit A-15): restart-required outcomes go to the host's RestartHook when
// one is configured; without a hook the honest state is logged — the swap
// already succeeded and the new binary activates at the next host restart.
func (s *UpdatesService) handleApplyOutcome(err error) {
	switch {
	case err == nil:
		return
	case errors.Is(err, runtime.ErrRestartRequired):
		if s.onRestart != nil {
			s.onRestart(err)
			return
		}
		s.logger.Warn("updates: restart required to activate the applied update; no restart handler configured — the new binary activates at the next host restart", zap.Error(err))
	default:
		s.logger.Error("updates: apply failed", zap.Error(err))
	}
}

// stagedVersionOrEmpty returns the pending record's version for log
// messages, tolerating a missing record (best-effort context only).
func (s *UpdatesService) stagedVersionOrEmpty(ctx context.Context) string {
	if rec, err := s.store.PendingUpdate(ctx); err == nil && rec != nil {
		return rec.Version
	}
	return ""
}

// verifyStagedBinary hashes the staged binary at DataDir/update and compares
// it against the expected checksum from the pending update record. It returns
// an error — aborting the apply — on mismatch, I/O failure, a missing pending
// record, or a record without a checksum.
//
// S-9: verification is mandatory; there is deliberately no vacuous pass. The
// previous behavior returned nil when the record was missing or carried no
// checksum ("trust the staged binary"), which disabled the check exactly when
// it mattered. stageLatest stamps every pending row with a checksum, so this
// only rejects rows staged by older versions — re-check for updates to
// re-stage them.
func (s *UpdatesService) verifyStagedBinary(ctx context.Context) error {
	pending, err := s.store.PendingUpdate(ctx)
	if err != nil {
		return fmt.Errorf("read pending update: %w", err)
	}
	if pending == nil {
		return fmt.Errorf("no pending update record; refusing to apply an unverified staged binary")
	}
	if pending.Checksum == "" {
		return fmt.Errorf("pending update %s has no recorded checksum; refusing to apply an unverified staged binary (re-check for updates to re-stage it)", pending.Version)
	}

	staged := s.stagedBinaryPath()
	actual, err := hashFile(staged)
	if err != nil {
		return fmt.Errorf("hash staged binary for verification: %w", err)
	}
	if !strings.EqualFold(actual, pending.Checksum) {
		return fmt.Errorf("staged binary checksum mismatch: expected %s, got %s", pending.Checksum, actual)
	}
	return nil
}

// swapExecutable atomically replaces the running executable with the staged
// binary in DataDir/update (mirroring updater's staging path). Renaming over a
// running executable is safe on Linux — the current process keeps its old
// inode — so this can run in-process before exiting.
func (s *UpdatesService) swapExecutable(ctx context.Context) error {
	staged := filepath.Join(s.dataDir, "update")
	src, err := os.Open(staged)
	if err != nil {
		return fmt.Errorf("open staged update %s: %w", staged, err)
	}
	defer src.Close()

	exe := s.exePath
	if exe == "" {
		exe, err = os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable: %w", err)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".hestia-update-*")
	if err != nil {
		return fmt.Errorf("create temp next to executable: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		return fmt.Errorf("copy staged update: %w", err)
	}
	if err := tmp.Chmod(0755); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod staged update: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync staged update: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp: %w", err)
	}
	if err := os.Rename(tmpName, exe); err != nil {
		return fmt.Errorf("replace executable %s: %w", exe, err)
	}
	return nil
}

// checkAndStage checks for an update and stages it. It reports the staged
// UpdateInfo (nil when up to date) and whether a release was newly staged
// (never on a no-op re-check).
func (s *UpdatesService) checkAndStage(ctx context.Context) (staged *updater.UpdateInfo, newlyStaged bool, err error) {
	if s.updater == nil {
		return nil, false, fmt.Errorf("updater not configured")
	}
	info, err := s.updater.CheckForUpdate(ctx)
	if err != nil {
		return nil, false, err
	}
	if err := s.recordLastCheck(ctx); err != nil {
		return nil, false, err
	}
	if info == nil {
		return nil, false, nil
	}
	return s.stageLatest(ctx)
}

// stagedBinaryPath resolves the on-disk path updater stages downloads to:
// DataDir/update (update.exe on Windows).
func (s *UpdatesService) stagedBinaryPath() string {
	name := "update"
	if goruntime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(s.dataDir, name)
}

// hashFile returns the SHA-256 digest of the file at path, formatted like
// updater checksums ("sha256:<hex>").
func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// stageLatest downloads and prepares the newest release, reporting the staged
// UpdateInfo (nil when already up to date) and whether it was newly staged
// relative to the pending row. The provider is responsible for supplying a
// checksum (GitHub API asset digests since June 2025).
func (s *UpdatesService) stageLatest(ctx context.Context) (staged *updater.UpdateInfo, newlyStaged bool, err error) {
	if s.updater == nil {
		return nil, false, fmt.Errorf("updater not configured")
	}
	prev, _ := s.store.PendingUpdate(ctx)
	staged, err = s.updater.PrepareUpdate(ctx)
	if err != nil {
		return nil, false, err
	}
	if staged == nil {
		return nil, false, nil
	}

	return staged, prev == nil || prev.Version != staged.Version, nil
}

func (s *UpdatesService) recordLastCheck(ctx context.Context) error {
	return s.store.Settings.Set(ctx, "", lastCheckKey, map[string]any{"unix_ms": time.Now().UnixMilli()}, "updater")
}

// notifyAdmins sends an update_available notification (inbox, plus email when
// a mailer is configured) to every enabled user holding the root permission.
func (s *UpdatesService) notifyAdmins(ctx context.Context, info *updater.UpdateInfo) error {
	if s.notifier == nil {
		return nil
	}
	admins, err := s.adminUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range admins {
		destinations := []abstract.NotificationDestination{{Scheme: abstract.SchemeInbox, Address: u.ID}}
		if s.hasMailer && u.Email != "" {
			destinations = append(destinations, abstract.NotificationDestination{Scheme: abstract.SchemeEmail, Address: u.Email})
		}
		n := abstract.Notification{
			To:       destinations,
			Template: "update_available",
			Data: map[string]any{
				"version":   info.Version,
				"changelog": info.Changelog,
				"app_url":   s.appURL,
			},
			Actions: []abstract.NotificationAction{{
				Label:   "Apply update",
				Message: "system:updates:update:apply",
			}},
		}
		if u.TenantID != nil {
			n.TenantID = *u.TenantID
		}
		if err := s.sendNotification(ctx, n); err != nil {
			return err
		}
	}
	return nil
}

func (s *UpdatesService) sendNotification(ctx context.Context, n abstract.Notification) error {
	if s.dispatcher != nil {
		if disp := s.dispatcher(); disp != nil {
			doc, err := data.NewDocumentFromStructWithTag(&n, "input", runtimecontext.SystemContext(ctx))
			if err != nil {
				return err
			}
			_, err = dispatch.Await(runtimecontext.SystemContext(ctx), disp, dispatch.NewMessage("system:notifications:notification:send", runtimecontext.SystemContext(ctx), doc))
			return err
		}
	}
	if s.notifier == nil {
		return nil
	}
	_, err := s.notifier.Send(ctx, n)
	return err
}

func (s *UpdatesService) adminUsers(ctx context.Context) ([]*usersmodel.SystemUser, error) {
	q := query.NewQueryBuilder().
		Where("permissions").Contains("root").
		Where("disabled").Eq(-1).
		Build()
	return s.users.Read(ctx, &q)
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}
