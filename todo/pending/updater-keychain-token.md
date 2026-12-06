# Self-update: OS keychain secret resolution for updater tokens

**Status:** proposed — no implementation started.
**Opened:** 2026-12-06
**Owner:** unassigned
**Related:** `core/runtime/env.go` (`providerFromEnv` / `ApplyEnvOverrides`),
`core/runtime/config.go` (`SelfUpdateConfig`), `core/system/updates/*`,
`utils/wails/setup.go` (desktop/local hosts), Hedwig desktop Wails v3 migration.

## Goal

Let Hestia resolve self-update credentials from the OS keychain so desktop
(local/Wails) apps can use the same GitHub-releases update path as servers
without embedding a PAT in source, build flags, or a world-readable file.

The motivating case: Hedwig desktop should use the same updater path as
`hedwig-server` (GitHub provider, `UPDATE_*` config). Private release assets
require `UPDATE_GITHUB_TOKEN`. Server installs can provision a root-owned env
file (`/etc/hedwig/hedwig.env`, `0600`) via the install script; desktop apps run
as a user and need a per-user secret store.

## Why this belongs in Hestia

- Hestia owns config loading and updater wiring: env/config -> `SelfUpdateConfig`
  -> `providerFromEnv()` -> `updates.HandleStartup` / `UpdatesService`.
- The GitHub PAT (and future provider tokens) is a secret input to that same
  path; keychain lookup is config/secret resolution, not app UI.
- Both desktop and server consumers benefit. Server can keep env files; desktop
  gets a native secret store. Behavior stays consistent across hosts.

## Proposed shape

### 1. Secret resolver abstraction (core/runtime or a small `core/secrets` pkg)

```go
type SecretResolver interface {
    Get(ctx context.Context, key string) (string, error)
    Set(ctx context.Context, key, value string) error
    Delete(ctx context.Context, key string) error
}
```

Implementations:
- `env`/noop fallback (default): read-only, returns not found.
- Linux: Secret Service (libsecret / D-Bus `org.freedesktop.secrets`) behind a
  build tag / runtime availability check; no-op when no session bus/keyring.
- macOS: Keychain Services.
- Windows: Credential Manager.

Keep the dependency surface small and OS-specific; avoid CGO where practical
(prefer D-Bus / native APIs) but do not block on that.

### 2. Key naming

Namespace by project/app to avoid collisions:

- service: `hestia:<ProjectName>` (or `ProjectName`); e.g. `hedwig-desktop`.
- account/key: stable names such as `updates.github.token`.

Do not derive names from repo coordinates; the configured project name is the
local identity boundary.

### 3. Config precedence

For updater credentials (minimum: `UPDATE_GITHUB_TOKEN`; evaluate also
`UPDATE_SERVER_CLIENT_TOKEN`):

1. explicit env/config value (current behavior)
2. OS keychain value
3. empty / provider validation error as today

This preserves server env-file deployments and allows desktop to be configured
once via keychain.

### 4. Management surface

Desktop users need a way to set the token without editing files.

Options (pick one, keep minimal):
- CLI command: `hedwig updates token set` / `hestia ...` (depends on command
  router / CLI shape).
- Hestia operation, e.g. `system:updates:credentials:set` (root-only,
  local-auth), that writes to keychain and never echoes the value.
- Both (CLI calls the same service).

Also provide delete/clear and a non-secret status indicator ("token configured:
keychain/env/none") without returning the token.

### 5. Desktop update path (consumer follow-up, not Hestia core)

To make "same path as server" real for Hedwig desktop:
- configure `SelfUpdate` for desktop builds (owner/repo/asset pattern; no
  `UPDATE_SYSTEMD`).
- publish desktop release assets with a stable asset naming pattern.
- decide restart/apply behavior for a Wails app (no systemd restart hook).
- show Updates settings when updater is configured/capable (currently hidden for
  desktop builds).
- prefer public release assets when possible; keychain is for private feeds.

## Tasks

- [ ] Confirm scope: which secrets are keychain-managed (`UPDATE_GITHUB_TOKEN`
  only, or also server-provider client token / other updater secrets).
  - **Details:** start with GitHub token; keep resolver generic.
- [ ] Add secret resolver interface + default env/noop implementation.
  - **Files:** `core/runtime/` or new `core/secrets/` package.
- [ ] Implement OS keychain backends (Linux/macOS/Windows) with build tags and
  safe fallback when unavailable.
  - **Details:** Linux should work in normal desktop sessions (Secret Service).
    Headless/systemd services may have no keyring; env remains supported.
- [ ] Wire resolver into self-update config/provider construction.
  - **Details:** lookup happens only when env/config token is empty; never log
    or persist resolved secret; preserve existing env override behavior.
  - **Files:** `core/runtime/env.go`, `core/runtime/config.go`,
    `core/system/updates/*` as needed.
- [ ] Add management command/API for set/delete/status (no secret readback).
  - **Details:** root/local-admin gated; audit the action but not the value.
- [ ] Add tests (resolver precedence, no-secret logging/readback, provider
  construction with keychain fallback, unavailable-keyring behavior).
- [ ] Document config/precedence and desktop provisioning.

## Open questions

- Should token storage be keyed per project name only, or include provider/repo
  to support multiple update feeds?
- Where should the management surface live: CLI, system message, or both?
- Linux backend: libsecret/Secret Service via D-Bus (preferred, no CGO) vs
  `go-keyring`/other dependency?
- Should server deployments also be able to read from keychain when a user
  session/keyring exists, or keep keychain as an explicit opt-in?
- How does desktop apply/restart after `ApplyUpdate` without systemd? (Hedwig
  follow-up; may need a Wails restart hook.)
- Should updater "configured" capability/reporting distinguish "token missing"
  vs "provider missing" for actionable UI?
