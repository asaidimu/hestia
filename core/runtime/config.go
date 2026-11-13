// @note #org-20260821-003 todo : Split config.go into types.go, defaults.go, and env.go
// @status=open
// @priority=P2
// @tags=#organization,#refactor
//
// config.go currently contains 3 unrelated concerns in 321 lines:
// - Config, SelfUpdateConfig, CookieConfig types (data structures)
// - Default constants and DefaultConfig() (defaults)
// - LoadConfig, env helpers, resolveDataDir (env loading)
//
// A human looking for Config struct would guess config.go (correct), but
// a human looking for env helpers would guess env.go (which exists but
// only has ApplyEnvOverrides). The file mixes type definitions with
// runtime behavior.
//
// Resolution:
//  1. Create types.go with Config, SelfUpdateConfig, CookieConfig structs
//  2. Create defaults.go with Default* constants and DefaultConfig()
//  3. Keep config.go with LoadConfig, env helpers, resolveDataDir
//     (or rename to load.go for clarity)
//
// This also addresses #so98l5 and #r9i7ec by consolidating env resolution.
//
// Files affected:
// - core/runtime/config.go (split into 3 files)
// - core/runtime/env.go (consider merging ApplyEnvOverrides into config.go)
// - core/hestia.go (imports Config)
package runtime

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/asaidimu/updater"
	"github.com/joho/godotenv"

	"github.com/asaidimu/hestia/core/abstract"
)

// @note #so98l5 todo : Define a proper config package.
// @status resolved
// Consider the state of this collection of adhoc helpers
// that are duplicated everywhere. It would be best to define
// a single package that holds all configs, arbitary or otherwise,
// backed by a schema generated from a struct. Anansi is not just a
// data layer but a data contract.

const (
	DefaultPort          = 8090
	DefaultBcryptCost    = 12
	DefaultLogMaxSize    = 100
	DefaultLogMaxAge     = 30
	DefaultLogMaxBackups = 5

	DefaultSessionTTL = 8 * time.Hour
	DefaultIdleTTL    = 30 * time.Minute
	DefaultRefreshTTL = 15 * time.Minute
	DefaultResetTTL   = 5 * time.Minute

	DefaultAPIPrefix     = "/api"
	DefaultSessionCookie = "session"
	DefaultSessionPath   = "/"

	// SessionSecret has no default constant on purpose: a secret that ships
	// in a public repo makes every session and reset token forgeable. It is
	// provisioned by EnsureSessionSecret (operator config or generated and
	// persisted in the data dir) — see secret.go.
	sessionSecretFileName = "session.key"
)

type PersistenceDeps = abstract.PersistenceDeps
type PersistenceFactory = abstract.PersistenceFactory

type Config struct {
	Port          int
	DataDir       string
	DBPath        string
	SessionSecret string
	LogPath       string
	LogMaxSize    int
	LogMaxAge     int
	LogMaxBackups int
	BlobsDir      string
	BcryptCost    int
	SessionTTL    time.Duration
	IdleTTL       time.Duration
	RefreshTTL    time.Duration
	// TrustedProxyHops is the number of reverse proxies in front of the
	// HTTP server (S-7). Zero (default) means proxy headers are ignored
	// and RemoteAddr is authoritative.
	TrustedProxyHops int

	Version    string
	SelfUpdate *SelfUpdateConfig

	PersistenceFactory PersistenceFactory

	AdminEmail        string
	AdminPassword     string
	ForceBootstrapped bool
	APIPrefix         string
	StaticFS          fs.FS
	CookieConfig      CookieConfig
	AllowedOrigins    []string
	Mailer            MailerConfig
	AppURL            string

	// Workflows carries the Hermes workflow runtime knobs (secure workflow
	// runtime spec, Phase 1). All zero values keep Hermes' documented
	// defaults; the action log then grows unboundedly by design (it is the
	// audit/recovery trail) and is pruned only when MaxLogAge is set.
	Workflows WorkflowsRuntimeConfig
}

// WorkflowsRuntimeConfig configures the durable workflow runtime. It lives in
// runtime (a leaf package) because ProviderSet.InitModels builds the holder
// and ApplyEnvOverrides overlays the env knobs.
type WorkflowsRuntimeConfig struct {
	// DefinitionPolicy governs resume/re-arm when a definition drifted from
	// the one a run was recorded under: "" / "warn" (default) proceeds and
	// tags the run meta; "require-same" refuses the resume.
	DefinitionPolicy string

	// Retention knobs (see hermes runtime.Options documentation):
	// StoreGrace overrides the terminal-run state-store read horizon;
	// RunHistoryTTL bounds in-memory run meta/outcome history; MaxLogAge
	// prunes whole terminal runs from the durable action log; EventTTL drops
	// stale buffered watch events; MaxActiveRuns gates concurrent executing
	// segments; MaxStateBytes budgets a run's initial state.
	StoreGrace           time.Duration
	RunHistoryTTL        time.Duration
	MaxLogAge            time.Duration
	EventTTL             time.Duration
	MaxStateBytes        int64
	MaxActiveRuns        int
	DisableFoldSnapshots bool
}

// SelfUpdateConfig enables hestia's built-in self-update service. It lives in
// runtime (a leaf package) because both core/hestia.go and the updates service
// need it, and neither can import the service without a cycle.
type SelfUpdateConfig struct {
	// Provider is where updates come from: updater.NewGitHubProvider,
	// updater.NewServerProvider, or a custom updater.Provider. When nil, the
	// provider is resolved from UPDATE_GITHUB_* / UPDATE_SERVER_* env vars.
	Provider updater.Provider

	// CheckSchedule is a cron expression for the recurring check; empty
	// disables the scheduled job (manual checks still work). Default "@every 24h".
	CheckSchedule string

	// DataDir is where staged update binaries live. Defaults to conf.DataDir.
	DataDir string
	// ExecutablePath is where the new binary is copied on swap. Defaults to os.Executable().
	ExecutablePath string

	// ForwardArguments restores the original CLI arguments after the swap.
	ForwardArguments bool
	// AutoApply applies an available update automatically during the scheduled
	// check. Default false — ApplyUpdate is always the explicit admin action.
	AutoApply bool

	// SystemdMode deploys the process as a systemd-managed daemon. Instead of
	// the spawn-and-swap handoff (ApplyUpdate spawning a --perform-update
	// child that replaces the executable), apply copies the staged binary over
	// the executable in place and then exits cleanly, letting systemd's
	// Restart=always launch the new binary as a tracked unit. Requires the
	// executable path to be writable by the service user.
	SystemdMode bool
}

type CookieConfig struct {
	Domain      string
	Secure      bool
	HTTPOnly    bool
	SameSite    abstract.SameSite
	SessionName string
	SessionPath string
}

func DefaultConfig() *Config {
	// SessionSecret is intentionally left empty: EnsureSessionSecret
	// provisions it (or boot fails loudly).
	return &Config{
		Port:           DefaultPort,
		BcryptCost:     DefaultBcryptCost,
		SessionTTL:     DefaultSessionTTL,
		IdleTTL:        DefaultIdleTTL,
		RefreshTTL:     DefaultRefreshTTL,
		LogMaxSize:     DefaultLogMaxSize,
		LogMaxAge:      DefaultLogMaxAge,
		LogMaxBackups:  DefaultLogMaxBackups,
		APIPrefix:      DefaultAPIPrefix,
		AllowedOrigins: []string{},
		CookieConfig: CookieConfig{
			Secure:      true,
			HTTPOnly:    true,
			SameSite:    abstract.SameSiteStrictMode,
			SessionName: DefaultSessionCookie,
			SessionPath: DefaultSessionPath,
		},
	}
}

func resolveDataDir(projectName string) string {
	if d := os.Getenv("APP_DATA_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, projectName)
	}
	home, err := os.UserHomeDir()
	if err == nil {
		d := filepath.Join(home, ".local", "share", projectName)
		_ = os.MkdirAll(d, 0700)
		return d
	}
	return "./data"
}

func envString(key string) (string, bool) {
	if v := os.Getenv(key); v != "" {
		return v, true
	}
	return "", false
}

func envInt(key string) (int, bool) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n, true
		}
	}
	return 0, false
}

func envInt64(key string) (int64, bool) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n, true
		}
	}
	return 0, false
}

func envDuration(key string) (time.Duration, bool) {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d, true
		}
	}
	return 0, false
}

func envBool(key string) (bool, bool) {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b, true
		}
	}
	return false, false
}

func LoadConfig(projectName string) (*Config, error) {
	// Precedence (lowest wins last): process env < .env < .env.dev. Overload
	// (not Load) so each file overrides the layer below it.
	_ = godotenv.Overload()
	_ = godotenv.Overload(".env.dev")

	cfg := DefaultConfig()

	if projectName == "" {
		projectName = "hestia"
	}

	cfg.DataDir = resolveDataDir(projectName)
	_ = os.MkdirAll(cfg.DataDir, 0700)

	cfg.DBPath = filepath.Join(cfg.DataDir, projectName+".db")
	cfg.LogPath = filepath.Join(cfg.DataDir, "server.log")

	blobsDir := os.Getenv("BLOBS_DIR")
	if blobsDir == "" {
		blobsDir = filepath.Join(cfg.DataDir, "blobs")
	}
	cfg.BlobsDir = blobsDir
	_ = os.MkdirAll(cfg.BlobsDir, 0700)

	applyCommonEnvOverrides(cfg)

	// Provision the session signing secret last so an explicit SESSION_SECRET
	// (env or .env) wins over the persisted per-install secret.
	if err := EnsureSessionSecret(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// applyCommonEnvOverrides applies environment-backed knobs that are shared
// between LoadConfig (startup) and ApplyEnvOverrides (Setup). Non-empty env
// values override; absent values leave conf untouched.
func applyCommonEnvOverrides(cfg *Config) {
	if n, ok := envInt("PORT"); ok {
		cfg.Port = n
	}
	if n, ok := envInt("BCRYPT_COST"); ok {
		cfg.BcryptCost = n
	}
	if d, ok := envDuration("SESSION_TTL"); ok {
		cfg.SessionTTL = d
	}
	if d, ok := envDuration("SESSION_IDLE_TTL"); ok {
		cfg.IdleTTL = d
	}
	if d, ok := envDuration("SESSION_REFRESH_TTL"); ok {
		cfg.RefreshTTL = d
	}
	if v := os.Getenv("API_PREFIX"); v != "" {
		cfg.APIPrefix = v
	}
	if v := os.Getenv("COOKIE_DOMAIN"); v != "" {
		cfg.CookieConfig.Domain = v
	}
	if b, ok := envBool("COOKIE_SECURE"); ok {
		cfg.CookieConfig.Secure = b
	}
	if v := os.Getenv("COOKIE_SAMESITE"); v != "" {
		cfg.CookieConfig.SameSite = parseSameSite(v)
	}
	if v := os.Getenv("SESSION_COOKIE_NAME"); v != "" {
		cfg.CookieConfig.SessionName = v
	}
	if v := os.Getenv("SESSION_COOKIE_PATH"); v != "" {
		cfg.CookieConfig.SessionPath = v
	}
	if secret, ok := envString("SESSION_SECRET"); ok {
		cfg.SessionSecret = secret
	}
	if n, ok := envInt("TRUSTED_PROXY_HOPS"); ok {
		cfg.TrustedProxyHops = n
	}
	if v := os.Getenv("HERMES_DEFINITION_POLICY"); v != "" {
		cfg.Workflows.DefinitionPolicy = v
	}
	if d, ok := envDuration("HERMES_STORE_GRACE"); ok {
		cfg.Workflows.StoreGrace = d
	}
	if d, ok := envDuration("HERMES_RUN_HISTORY_TTL"); ok {
		cfg.Workflows.RunHistoryTTL = d
	}
	if d, ok := envDuration("HERMES_MAX_LOG_AGE"); ok {
		cfg.Workflows.MaxLogAge = d
	}
	if d, ok := envDuration("HERMES_EVENT_TTL"); ok {
		cfg.Workflows.EventTTL = d
	}
	if n, ok := envInt64("HERMES_MAX_STATE_BYTES"); ok {
		cfg.Workflows.MaxStateBytes = n
	}
	if n, ok := envInt("HERMES_MAX_ACTIVE_RUNS"); ok {
		cfg.Workflows.MaxActiveRuns = n
	}
	if b, ok := envBool("HERMES_DISABLE_FOLD_SNAPSHOTS"); ok {
		cfg.Workflows.DisableFoldSnapshots = b
	}
	if v := os.Getenv("DB_PATH"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("LOG_PATH"); v != "" {
		cfg.LogPath = v
	}
	if v := os.Getenv("BLOBS_DIR"); v != "" {
		cfg.BlobsDir = v
	}
	if v := os.Getenv("ALLOWED_ORIGINS"); v != "" {
		parts := strings.Split(v, ",")
		cfg.AllowedOrigins = make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				cfg.AllowedOrigins = append(cfg.AllowedOrigins, p)
			}
		}
	}
	if b, ok := envBool("FORCE_BOOTSTRAPPED"); ok {
		cfg.ForceBootstrapped = b
	}
	if v := os.Getenv("SMTP_HOST"); v != "" {
		cfg.Mailer.SMTPHost = v
	}
	if n, ok := envInt("SMTP_PORT"); ok {
		cfg.Mailer.SMTPPort = n
	}
	if v := os.Getenv("SMTP_USERNAME"); v != "" {
		cfg.Mailer.SMTPUsername = v
	}
	if v := os.Getenv("SMTP_PASSWORD"); v != "" {
		cfg.Mailer.SMTPPassword = v
	}
	if v := os.Getenv("SMTP_FROM"); v != "" {
		cfg.Mailer.FromAddress = v
	}
	if v := os.Getenv("SMTP_FROM_NAME"); v != "" {
		cfg.Mailer.FromName = v
	}
	if v := os.Getenv("SMTP_AUTH_TYPE"); v != "" {
		cfg.Mailer.SMTPAuthType = v
	}
	if v := os.Getenv("APP_URL"); v != "" {
		cfg.AppURL = v
	}
	// NOTE: Version is intentionally NOT overridable via environment variable.
	// It must be baked into the binary at build time via -ldflags
	// ("-X main.version=vX.Y.Z" or equivalent). Allowing APP_VERSION to
	// override it would cause a freshly-swapped binary to inherit the old
	// process's version string from the environment, making Status report the
	// wrong version after a successful self-update.
}

func parseSameSite(s string) abstract.SameSite {
	switch strings.ToLower(s) {
	case "lax":
		return abstract.SameSiteLaxMode
	case "none":
		return abstract.SameSiteNoneMode
	default:
		return abstract.SameSiteStrictMode
	}
}
