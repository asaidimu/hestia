import type { SimplePersistence } from "@asaidimu/utils-persistence";
import { ReactiveDataStore } from "@asaidimu/utils-store";
import { HestiaAuth } from "./system/auth/store";
import { HestiaCollections } from "./system/collections/store";
import {
  HttpTransport,
  type Transport,
  type IdentityProvider,
  type HestiaResponse,
  type DispatchInput,
} from "./core/client";
import type { RouteName } from "./core/routes.gen";
import { WailsTransport } from "./core/wails-transport";
import type { HestiaCollection } from "./core/collection";
import type { HestiaDataView } from "./core/data-view";
import { HestiaKeyStore } from "./system/apikeys/store";
import { HestiaUsers } from "./system/users/store";
import type { UserIdentity } from "./system/users/types";
import { HestiaAuditLogs } from "./system/audit/store";
import { HestiaAppLogs } from "./system/logs/store";
import { HestiaPolicies } from "./system/policies/store";
import { HestiaRules } from "./system/policies/rules";
import { HestiaBlobClient } from "./system/blobs/store";
import type { LocalBlobCapability, UploadPersistence } from "./system/blobs/types";
import { HestiaCore } from "./system/core/store";
import { HestiaNotificationStore } from "./system/notifications/store";
import { HestiaScheduleStore } from "./system/schedules/store";
import { HestiaSettingStore } from "./system/settings/store";
import { HestiaUpdates } from "./system/updates/store";
import { HestiaWorkflowStore } from "./system/workflows/store";
import { HestiaOperations } from "./system/operations/store";

export interface HestiaConfig<R extends string = RouteName> {
  baseUrl: string;
  apiPrefix?: string;
  apiKey?: string;
  persistence?: SimplePersistence<AuthState>;
  uploadPersistence?: UploadPersistence;
  transport?: Transport<R>;
  /**
   * Native-dialog blob transfer, implemented by the host (e.g. Wails in local
   * mode). When omitted it is taken from a WailsTransport's config.
   */
  localBlobs?: LocalBlobCapability;
  /**
   * Start/stop the 5-minute session heartbeat automatically as the local
   * identity appears and disappears. Defaults to true; set false to manage it
   * with startHeartbeat()/stopHeartbeat().
   */
  autoHeartbeat?: boolean;
}

interface AuthState {
  identity: UserIdentity | null;
}

/*
 * @note #worb9o issue : Weak Authentication State persistence
 * @status resolved
 * @priority high
 *
 * Opening two tabs on the same browser client causes the user to be
 * deauthenticated
 *
 * Resolved 2026-12-13: two things combined to sign every tab out. (1) The
 * session heartbeat refreshes after 15 minutes, rotating the session ID and
 * revoking the previous one; a request already in flight in the other tab (or
 * another concurrent request of the same tab) still carried the previous
 * cookie, failed with TOKEN_REVOKED and its 401 cleared the shared browser
 * cookie. The server now keeps a short grace window for rotated-out session IDs
 * (credentialProvider.rotatedSuccessor) and no longer clears the cookie for a
 * TOKEN_REVOKED failure. (2) This client treated any 401 as proof that the
 * persisted identity was dead. handleUnauthorized now asks the server
 * (auth.session()) before wiping identity, so a race in one request cannot
 * erase the cross-tab auth state other tabs depend on.
 */

/*
 * @note #o43rr0 issue : Creating a client leaks open handles that prevent graceful shutdown
 * @status resolved
 *
 * once a client is created, it blocks the process from exiting, while this is
 * fine in the browser, on node it means that applications will suspend
 * indefinitely after completing it's main routine.
 * We should figure out where the hold up is to either eliminate it or provide
 * manual controls such as HestiaClient.release() or HestiaClient.close()
 * Key areas to check are the notification streams, keep alive connections or
 * heartbeats;
 *
 * Resolved 2026-11-28: HestiaClient.close() now unsubscribes the identity
 * watcher, stops the heartbeat, closes the auth BroadcastChannel, calls
 * transport.close() (which aborts tracked SSE streams) and disposes the
 * store/persistence. Idempotent; MockHestia.destroy() uses it too.
 */

// @note #rt8e2m todo : Make route table extensible for downstream modules
// @see #pfdc4p
// @status resolved
// Resolved: all three pieces landed: HttpTransport extraRoutes with fail-fast built-in collision checks; core/runtime/route owns BuildTable/RenderTypeScript/RenderJSON and cmd/gen-routes is a thin wrapper; hestia generate routes boots internal/autogen/modules.go against in-memory SQLite and supports --out/--const/--format/--command/--only-custom/--exclude-prefix. go generate still produces the same routes.gen.ts.
//
// Split into three small changes so core and downstream implementations share
// one HttpTransport and one route-derivation path:
//
// 1. Client: accept extra routes in HttpTransport
//    File: client/packages/core/core/client.ts
//    - Define `export type RouteTable<R extends string = string> = Readonly<Record<R, RouteDoc>>`.
//    - Add optional 5th constructor param `extraRoutes?: RouteTable<Exclude<R, never>>`
//      on `HttpTransport<R extends string = RouteName>` (keeps positional API intact).
//    - Store `private readonly routeTable = extraRoutes ? { ...ROUTE_TABLE, ...extraRoutes } : ROUTE_TABLE`.
//    - Replace direct `ROUTE_TABLE[name as keyof typeof ROUTE_TABLE]` lookups in
//      `dispatch()` and `routeUrl()` with `this.routeTable[name]`.
//    - Decide collision behavior when `extraRoutes` shadows a built-in key
//      (prefer failing fast or warning on `system:*` collisions).
//    - Update any tests/mocks referencing `ROUTE_TABLE` (e.g. routes tests / mock package).
//
// 2. Codegen: extract reusable route-table builder from cmd/gen-routes
//    Files: core/runtime/route/ (or cmd/hestia/core/gen/), cmd/gen-routes/main.go
//    - Extract registration -> `RouteDoc` conversion and TS/JSON rendering from
//      `cmd/gen-routes/main.go` into a shared Go helper accepting
//      `[]abstract.MessageRegistration` (or `*hestia.Application`).
//    - Keep skipping `r.Internal` and reuse `route.DeriveRoute` / `route.IntentToHTTPMethod`.
//    - Support emitting only extension routes (e.g. exclude `system:*` or core keys)
//      to avoid version skew with hestia's generated `ROUTE_TABLE`.
//    - Slim `cmd/gen-routes/main.go` down to a thin wrapper calling this helper.
//
// 3. CLI: wire `hestia generate routes` into cmd/hestia
//    Files: cmd/hestia/core/generate.go, cmd/hestia/core/sync.go
//    - Add `hestia generate routes` subcommand (with `--out`, `--const`, and
//      optional `--exclude-prefix` / `--only-custom` / `--format ts|json` flags).
//    - Since `hestia` cannot reflect arbitrary downstream Go packages directly,
//      run or scaffold a minimal `go run` bootstrap that loads the project's
//      `internal/autogen/modules.go` against an in-memory SQLite store and
//      feeds `app.Registrations()` into the shared helper.
//    - Optionally invoke `routes` generation from `hestia sync` after module
//      registry generation.
//
// Done when:
// - A downstream app generates its own `APP_ROUTES` with `hestia generate routes`.
// - `new HttpTransport<typeof ROUTE_TABLE | typeof APP_ROUTES>(..., APP_ROUTES)`
//   dispatches and resolves URLs for both core and extension routes without a
//   custom Transport implementation.
// - `go generate ./...` / `make generate` produces the same `routes.gen.ts`.

export class HestiaClient<R extends string = RouteName> {
  readonly store: ReactiveDataStore<AuthState>;
  readonly client: Transport<R>;
  readonly auth: HestiaAuth;
  readonly users: HestiaUsers;
  readonly keys: HestiaKeyStore;
  readonly policies: HestiaPolicies;
  readonly rules: HestiaRules;
  readonly auditLogs: HestiaAuditLogs;
  readonly appLogs: HestiaAppLogs;
  readonly collections: HestiaCollections;
  readonly blobs: HestiaBlobClient;
  readonly core: HestiaCore;
  readonly notifications: HestiaNotificationStore;
  readonly schedules: HestiaScheduleStore;
  readonly settings: HestiaSettingStore;
  readonly updates: HestiaUpdates;
  readonly workflows: HestiaWorkflowStore;
  readonly operations: HestiaOperations;
  private tokenProvider: IdentityProvider;
  private readonly apiKeyMode: boolean;
  private readonly autoHeartbeat: boolean;
  private authChannel?: BroadcastChannel;
  private applyingRemoteAuth = false;
  private unsubscribeIdentity?: () => void;
  private closing?: Promise<void>;

  constructor(config: HestiaConfig<R>) {
    this.store = new ReactiveDataStore<AuthState>(
      { identity: null },
      config.persistence,
    );

    const tokenProvider: IdentityProvider = {
      identity: () => this.store.get().identity,
      setIdentity: async (identity) =>
        void (await this.store.set({ identity })),
      clear: async () => void (await this.store.set({ identity: null })),
    };

    const apiPrefix = config.apiPrefix ?? "/api";
    const apiKeyHeaders = config.apiKey
      ? { "X-Api-Key": config.apiKey }
      : undefined;

    const onUnauthorized = () => {
      void this.handleUnauthorized();
    };

    this.tokenProvider = tokenProvider;
    this.apiKeyMode = !!config.apiKey;
    this.autoHeartbeat = config.autoHeartbeat !== false;
    if (config.transport instanceof WailsTransport) {
      config.transport.configure(config.baseUrl, apiPrefix, tokenProvider);
      config.transport.setOnUnauthorized(onUnauthorized);
      this.client = config.transport;
    } else {
      this.client =
        config.transport ??
        (new HttpTransport(
          config.baseUrl,
          apiPrefix,
          onUnauthorized,
          apiKeyHeaders,
        ) as Transport<R>);
    }

    const transport = this.client as Transport;
    this.auth = new HestiaAuth(transport, tokenProvider);
    this.users = new HestiaUsers(transport);
    this.keys = new HestiaKeyStore(transport);
    this.policies = new HestiaPolicies(transport);
    this.rules = new HestiaRules(transport);
    this.auditLogs = new HestiaAuditLogs(
      transport,
      config.baseUrl,
      apiPrefix,
    );
    this.appLogs = new HestiaAppLogs(transport, config.baseUrl, apiPrefix);
    this.collections = new HestiaCollections(transport);
    const localBlobs =
      config.localBlobs ??
      (config.transport instanceof WailsTransport
        ? config.transport.localBlobs
        : undefined);
    this.blobs = new HestiaBlobClient(
      transport,
      apiPrefix,
      config.uploadPersistence,
      localBlobs,
    );
    this.core = new HestiaCore(transport);
    this.notifications = new HestiaNotificationStore(transport);
    this.schedules = new HestiaScheduleStore(transport);
    this.settings = new HestiaSettingStore(transport);
    this.updates = new HestiaUpdates(transport);
    this.workflows = new HestiaWorkflowStore(transport);
    this.operations = new HestiaOperations(transport);

    // The identity is the single source of truth for the heartbeat and for
    // cross-tab signalling. Watching it (rather than the 401 handler) means a
    // login, logout, restore, refresh or expiry all behave the same way.
    this.unsubscribeIdentity = this.store.watch("identity", (state) => {
      if (state.identity) {
        if (this.autoHeartbeat) this.startHeartbeat();
      } else {
        this.stopHeartbeat();
      }
      if (!this.applyingRemoteAuth) {
        this.authChannel?.postMessage("changed");
      }
    });
    this.setupAuthChannel(config.baseUrl);
  }

  private setupAuthChannel(baseUrl: string): void {
    if (typeof BroadcastChannel === "undefined") return;
    const name = `hestia:auth:${baseUrl.replace(/\/+$/, "")}`;
    try {
      this.authChannel = new BroadcastChannel(name);
      // Node's BroadcastChannel keeps the event loop alive; it must not stop a
      // short-lived process (tests, scripts) from exiting.
      (this.authChannel as any).unref?.();
    } catch {
      return;
    }
    this.authChannel.addEventListener("message", () => {
      void this.applyRemoteAuthChange();
    });
  }

  private async applyRemoteAuthChange(): Promise<void> {
    if (this.applyingRemoteAuth) return;
    this.applyingRemoteAuth = true;
    try {
      await this.auth.session();
    } catch {
      // Offline or server error: keep the last known state. The server still
      // enforces authority on the next request.
    } finally {
      this.applyingRemoteAuth = false;
    }
  }

  private authRecheck?: Promise<void>;

  /**
   * A request came back 401. That is not by itself proof that the session is
   * gone: every tab of a browser shares one session cookie, and a sliding
   * refresh in another tab rotates it while this request was already in flight.
   * Ask the server (auth.session(), which does not re-trigger this handler) and
   * let it decide — only a 401 from the session check clears the persisted
   * identity. Transient failures keep the last known state instead of signing
   * the user out.
   */
  private handleUnauthorized(): Promise<void> {
    if (this.authRecheck) return this.authRecheck;
    this.authRecheck = (async () => {
      try {
        await this.auth.session();
      } catch {
        // Cannot confirm right now: keep the last known identity.
      }
    })().finally(() => {
      this.authRecheck = undefined;
    });
    return this.authRecheck;
  }

  // @note #auth-20261029-007 todo : onAuthStateChange has no unsubscribe and fires only on 401
  // @priority medium
  // @tags #client #ergonomics
  // @author claude
  // @status resolved
  //
  // Resolved: onAuthStateChange(cb) now returns an unsubscribe and is backed by store.watch("identity"), firing on login, logout, restore, refresh and 401 clears.
  // It now keeps a Set of callbacks, so several subscribers coexist, but it
  // returns nothing to unsubscribe and it fires only when a request gets 401,
  // not on login, logout or restore, despite the name. Consumers (the IAM
  // wrapper) therefore have to call back into their own provider to find out
  // what happened, and the client store and IAM store can drift.
  // Proposal: onAuthStateChange(cb: (identity: UserIdentity | null) => void):
  // () => void, backed by store.watch("identity"); keep 401 -> clear.

  // @note #auth-20261029-009 todo : No cross-tab auth signalling
  // @priority low
  // @tags #client #auth #ergonomics
  // @author claude
  // @see #auth-20261029-007
  // @status resolved
  //
  // Resolved: HestiaClient broadcasts only "changed" on hestia:auth:<baseUrl>; receivers re-run auth.session(). applyingRemoteAuth prevents ping-pong and claims are never broadcast.
  // Logout in tab A revokes the session id (blocklist) but tab B only learns at
  // its next heartbeat (up to 5 min) or 401. Login in tab A is never seen by
  // tab B. Proposal: post "changed" on a BroadcastChannel (name scoped to
  // baseUrl) after login/logout and, on receipt, re-run auth.session(). The
  // server stays the source of truth: never broadcast claims. Do not post from
  // the handler of a received message (ping-pong).

  onAuthStateChange(
    callback: (identity: UserIdentity | null) => void,
  ): () => void {
    return this.store.watch("identity", (state) => {
      callback(state.identity ?? null);
    });
  }

  // @note #auth-20261029-006 issue : authenticated() returns false without asking the server when local identity is null
  // @priority high
  // @tags #client #auth #ergonomics
  // @author claude
  // @see #auth-20261029-003
  // @status resolved
  //
  // Resolved: authenticated() asks the server via auth.session() when the local identity is null, keeping the apiKeyMode shortcut.
  // This is the direct cause of "every tab asks me to log in": a new tab has an
  // empty client store, so authenticated() answers false without a request even
  // though the HttpOnly cookie is valid. The name promises a server-confirmed
  // state but it only confirms when a local identity already exists.
  // Fix: once auth.session() exists (#auth-20261029-003) call it here
  // (null -> false, throw -> propagate), keeping the apiKeyMode shortcut. The
  // heartbeat is a poor probe because it carries no claims.

  async authenticated(): Promise<boolean> {
    if (this.apiKeyMode) return true;
    // A fresh tab has no local identity even though the HttpOnly cookie may be
    // valid, so ask the server instead of answering false from memory.
    if (this.tokenProvider.identity() === null) {
      return (await this.auth.session()) !== null;
    }
    try {
      await this.client.dispatch("system:core:heartbeat" as R, {
        notifyAuthStateChange: false,
      });
      return true;
    } catch {
      return false;
    }
  }

  private heartbeatTimer?: ReturnType<typeof setTimeout>;
  private defaultHeartbeatInterval = 5 * 60 * 1000;

  // @note #auth-20261029-008 todo : Heartbeat lifecycle is hand-managed by every consumer, and it is what keeps the session alive
  // @priority medium
  // @tags #client #auth #ergonomics
  // @author claude
  // @see #auth-20261029-001
  // @status resolved
  //
  // Resolved: HestiaClient watches store.identity and starts/stops the heartbeat automatically; autoHeartbeat:false plus start/stopHeartbeat remain as the opt-out.
  // Server session = 8h absolute (DefaultSessionTTL) with a 30min idle limit
  // (DefaultIdleTTL); any authenticated request after 15min (DefaultRefreshTTL)
  // re-issues the cookie, and NoRefreshCommands is never populated, so this
  // 5min heartbeat is what makes access uninterrupted while a tab is open.
  // Consumers must start/stop it by hand (the IAM wrapper does so only inside
  // onAuthenticate/onDeauthenticate), so a restored session, an expiry-driven
  // logout or a cross-tab logout never starts/stops it.
  // Proposal: HestiaClient owns it, starting when store.identity becomes
  // non-null and stopping on null; keep start/stopHeartbeat as an opt-out.
  // Every tab runs its own timer (N tabs, N heartbeats): harmless, but could be
  // leader-elected. A suspended machine can exceed the idle limit; a re-login
  // there is expected behaviour, not a bug.

  startHeartbeat(intervalMs?: number): void {
    // Already running with the default cadence: keep the existing timer so a
    // refresh/restore that re-sets the identity does not reset the interval.
    if (this.heartbeatTimer !== undefined && intervalMs === undefined) return;
    this.stopHeartbeat();
    const ms = intervalMs ?? this.defaultHeartbeatInterval;
    const tick = () => {
      this.heartbeatTimer = setTimeout(async () => {
        await this.#heartbeat();
        tick();
      }, ms);
    };
    tick();
  }

  stopHeartbeat(): void {
    if (this.heartbeatTimer !== undefined) {
      clearTimeout(this.heartbeatTimer);
      this.heartbeatTimer = undefined;
    }
  }

  async #heartbeat(): Promise<void> {
    try {
      await this.client.dispatch("system:core:heartbeat" as R);
    } catch {
      // dispatch already handled onAuthStateChanged
    }
  }

  /**
   * Dispatch a message directly through the configured transport, including
   * extension routes registered on a custom transport.
   */
  dispatch<T>(name: R, input?: DispatchInput): Promise<HestiaResponse<T>> {
    return this.client.dispatch<T>(name, input);
  }

  collection<T extends Record<string, any>>(name: string): HestiaCollection<T> {
    return this.collections.documents<T>(name);
  }

  view<T extends Record<string, any>>(name: string): HestiaDataView<T> {
    return this.collections.view<T>(name);
  }

  ready() {
    return this.client.ready();
  }

  /**
   * Release every long-lived handle this client owns: the auto-heartbeat
   * timer, the cross-tab BroadcastChannel, open streams and the persistence
   * adapter (including file watchers). Idempotent — repeated calls return the
   * same promise. Call this before a short-lived Node process exits or when
   * tearing down a browser application.
   */
  close(): Promise<void> {
    if (this.closing) return this.closing;
    this.closing = (async () => {
      this.unsubscribeIdentity?.();
      this.stopHeartbeat();
      this.authChannel?.close();
      await this.client.close?.();
      await this.store.dispose();
    })();
    return this.closing;
  }
}
