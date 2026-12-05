import { Call, JSONStream, type JSONSocket } from "@wailsio/runtime";
import { HestiaClient } from "../container";
import {
  WailsTransport,
  type WailsIdentityInfo,
  type WailsTransportConfig,
} from "../core/wails-transport";
import type { LoginResult } from "../system/auth/types";
import type {
  BlobMeta,
  BlobPickOptions,
  LocalBlobCapability,
  LocalBlobPickResult,
  LocalBlobProgress,
  LocalBlobSaveOptions,
  LocalBlobSavedFile,
  LocalBlobHostUploadOptions,
} from "../system/blobs/types";
import type { Document } from "../core/types";
import { SystemError } from "@asaidimu/utils-error";

/** Stable Go service path used by Hestia's Wails bridge. */
export const HESTIA_WAILS_SERVICE = "github.com/asaidimu/hestia/utils/wails.V3Service";

/** Must match `wails.BlobStreamName`. */
export const HESTIA_BLOB_STREAM = "hestia:blob";

/** Default mount point for host-held picked file tokens. */
export const HESTIA_LOCAL_BLOB_ROUTE = "/_hestia/local";

export interface WailsClientOptions {
  /** Override the Go service path for forks or unusual module paths. */
  service?: string;
  baseUrl?: string;
  apiPrefix?: string;
  localBlobs?: LocalBlobCapability;
  onUnauthorized?: () => void;
}

type BlobFrame =
  | { op: "progress"; id: string; sent?: number; total?: number }
  | { op: "done"; id: string; data?: unknown }
  | { op: "error"; id: string; code?: string; message?: string }
  | { op: "cancelled"; id: string };

interface PickFileRequest {
  title?: string;
  filters?: { display_name: string; pattern: string }[];
}

function cancelError(): SystemError {
  return new SystemError({ code: "CANCELLED", message: "blob transfer cancelled" });
}

function transferError(code: string, message: string): SystemError {
  return new SystemError({ code, message });
}

function newId(): string {
  return typeof crypto !== "undefined" && "randomUUID" in crypto
    ? crypto.randomUUID()
    : `blob_${Date.now()}_${Math.random().toString(36).slice(2)}`;
}

function openStream(): Promise<JSONSocket> {
  return new Promise((resolve, reject) => {
    const stream = JSONStream(HESTIA_BLOB_STREAM);
    if (stream.readyState === stream.OPEN) {
      resolve(stream);
      return;
    }
    const timer = setTimeout(() => {
      stream.onopen = null;
      stream.onerror = null;
      closeQuietly(stream);
      reject(
        transferError(
          "STREAM_UNAVAILABLE",
          "timed out opening the hestia:blob stream",
        ),
      );
    }, 10_000);

    stream.onopen = () => {
      clearTimeout(timer);
      resolve(stream);
    };
    stream.onerror = () => {
      clearTimeout(timer);
      reject(
        transferError(
          "STREAM_UNAVAILABLE",
          "could not open the hestia:blob stream",
        ),
      );
    };
  });
}

function closeQuietly(stream: JSONSocket) {
  try {
    stream.close();
  } catch {
    // already closed
  }
}

/**
 * Run one native transfer over a short-lived stream. Progress frames drive
 * `onProgress`; abort sends a cancel frame and rejects; a dismissed native
 * dialog resolves `undefined`.
 */
function runTransfer<T>(
  frame: Record<string, unknown>,
  onProgress?: (progress: LocalBlobProgress) => void,
  signal?: AbortSignal,
): Promise<T | undefined> {
  if (signal?.aborted) return Promise.reject(cancelError());

  return openStream().then(
    (stream) =>
      new Promise<T | undefined>((resolve, reject) => {
        const id = newId();
        let settled = false;

        const cleanup = () => {
          stream.onmessage = null;
          stream.onclose = null;
          signal?.removeEventListener("abort", onAbort);
          closeQuietly(stream);
        };

        const finish = (fn: () => void) => {
          if (settled) return;
          settled = true;
          cleanup();
          fn();
        };

        const onAbort = () => {
          try {
            stream.send({ op: "cancel", id });
          } catch {
            // stream already closed
          }
          finish(() => reject(cancelError()));
        };

        if (signal) signal.addEventListener("abort", onAbort, { once: true });

        stream.onmessage = (event: MessageEvent) => {
          const message = event.data as BlobFrame | null;
          if (!message || message.id !== id) return;

          switch (message.op) {
            case "progress": {
              const sent = message.sent ?? 0;
              const total = message.total ?? 0;
              onProgress?.({
                sent,
                total,
                percent: total > 0 ? Math.min(1, sent / total) : 0,
              });
              return;
            }
            case "done":
              finish(() => resolve(message.data as T));
              return;
            case "cancelled":
              if (signal?.aborted) finish(() => reject(cancelError()));
              else finish(() => resolve(undefined));
              return;
            case "error":
              finish(() =>
                reject(
                  transferError(
                    message.code ?? "BLOB_TRANSFER_FAILED",
                    message.message ?? "blob transfer failed",
                  ),
                ),
              );
              return;
          }
        };

        stream.onclose = () => {
          finish(() =>
            reject(
              transferError(
                "STREAM_CLOSED",
                "the hestia:blob stream closed before the transfer finished",
              ),
            ),
          );
        };

        stream.send({ ...frame, id });
      }),
  );
}

function callByName(service: string, method: string, ...args: unknown[]): Promise<any> {
  return Call.ByName(`${service}.${method}`, ...args) as Promise<any>;
}

/**
 * Packaged native-dialog blob capability. It talks to Hestia's stable Go
 * service by name, so downstream apps do not generate Wails bindings for
 * Hestia and do not copy a local blob bridge.
 */
export function createWailsLocalBlobs(
  options: Pick<WailsClientOptions, "service"> = {},
): LocalBlobCapability {
  const service = options.service ?? HESTIA_WAILS_SERVICE;

  async function pick(options: BlobPickOptions): Promise<LocalBlobPickResult[]> {
    const multiple = !!options.multiple;
    const request: PickFileRequest = {
      title: options.title ?? (multiple ? "Choose files" : "Choose a file"),
      filters: (options.filters ?? []).map((filter) => ({
        display_name: filter.displayName,
        pattern: filter.pattern,
      })),
    };

    if (multiple) {
      return (await callByName(service, "PickFiles", request)) as LocalBlobPickResult[];
    }
    const picked = (await callByName(service, "PickFile", request)) as
      | LocalBlobPickResult
      | undefined;
    return !picked || picked.token === "" ? [] : [picked];
  }

  return {
    pick,

    upload(
      options: LocalBlobHostUploadOptions,
    ): Promise<Document<BlobMeta> | undefined> {
      return runTransfer<Document<BlobMeta>>(
        {
          op: "upload",
          token: options.token,
          ns: options.ns,
          key: options.key,
          content_type: options.contentType,
          overwrite: !!options.overwrite,
        },
        options.onProgress,
        options.signal,
      );
    },

    pickAndSave(
      options: LocalBlobSaveOptions,
    ): Promise<LocalBlobSavedFile | undefined> {
      return runTransfer<LocalBlobSavedFile>(
        {
          op: "download",
          ns: options.ns,
          key: options.key,
          title: options.title,
        },
        options.onProgress,
        options.signal,
      );
    },

    async release(token: string): Promise<void> {
      try {
        await callByName(service, "ReleaseFile", token);
      } catch {
        // Idempotent: the host also expires tokens on a timer.
      }
    },

    url(token: string): string {
      return `${HESTIA_LOCAL_BLOB_ROUTE}/${encodeURIComponent(token)}`;
    },
  };
}

/** Build a Wails transport that calls Hestia by stable method name. */
export function createWailsTransport(
  options: WailsClientOptions = {},
): WailsTransport {
  const service = options.service ?? HESTIA_WAILS_SERVICE;
  const localBlobs = options.localBlobs ?? createWailsLocalBlobs({ service });
  const config: WailsTransportConfig = {
    bindings: {
      Dispatch: (request) => callByName(service, "Dispatch", request),
    },
    baseUrl: options.baseUrl ?? "",
    apiPrefix: options.apiPrefix ?? "/api",
    onUnauthorized: options.onUnauthorized,
    localBlobs,
    // The host runs Hestia's real HTTP server on a random loopback port.
    // Blob bodies and media streams go there because JSON bindings cannot
    // carry them and platform media backends cannot open wails:// URLs.
    connection: async () => {
      try {
        return await callByName(service, "Connection");
      } catch {
        return {
          baseUrl: options.baseUrl ?? "",
          apiPrefix: options.apiPrefix ?? "/api",
        };
      }
    },
  };
  return new WailsTransport(config);
}

/**
 * Wails client with identity-style helpers. The base HestiaClient remains the
 * API surface for collections, blobs and the rest of the SDK.
 */
export class WailsClient extends HestiaClient {
  readonly wails: WailsTransport;
  private readonly service: string;

  constructor(options: WailsClientOptions = {}) {
    const transport = createWailsTransport(options);
    super({
      baseUrl: options.baseUrl ?? "",
      apiPrefix: options.apiPrefix ?? "/api",
      transport,
    });
    this.wails = transport;
    this.service = options.service ?? HESTIA_WAILS_SERVICE;
  }

  /** Identity posture declared by the host. */
  identityInfo(): Promise<WailsIdentityInfo> {
    return this.wails.identityInfo();
  }

  /**
   * Replace the active desktop session for local_switch apps. The previous
   * session stays active if the new credentials are rejected.
   */
  async switchUser(email: string, password: string): Promise<LoginResult> {
    const info = await this.identityInfo();
    if (!info.supportsSwitch) {
      throw new SystemError({
        code: "USER_SWITCH_DISABLED",
        message: `identity style "${info.identityStyle}" does not support user switching`,
      });
    }

    await callByName(this.service, "SwitchUser", email, password);
    const session = await this.auth.session();
    if (!session) {
      throw new SystemError({
        code: "USER_SWITCH_FAILED",
        message: "the host switched users but returned no active session",
      });
    }
    return session;
  }
}

/**
 * Create a ready-to-use client for a Wails desktop app. The returned client
 * has the packaged native blob capability wired in; browser web clients should
 * use `new HestiaClient(...)` directly instead.
 */
export function createWailsClient(options: WailsClientOptions = {}): WailsClient {
  return new WailsClient(options);
}

export { WailsTransport } from "../core/wails-transport";
export type {
  WailsConnectionInfo,
  WailsIdentityInfo,
  WailsIdentityStyle,
  WailsTransportConfig,
} from "../core/wails-transport";
