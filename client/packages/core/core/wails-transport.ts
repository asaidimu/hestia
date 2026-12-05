import { Once } from "@asaidimu/utils-sync";
import {
  type Transport,
  HttpTransport,
  HestiaResponse,
  type IdentityProvider,
  type RequestOptions,
  type StreamHandlers,
  type StreamOptions,
  type DispatchInput,
} from "./client";
import type { RouteName } from "./routes.gen";
import type { LocalBlobCapability } from "../system/blobs/types";
import { SystemError } from "@asaidimu/utils-error";

interface WailsDispatchPayload {
  name: string;
  arguments: Record<string, string>;
  modifiers: Record<string, string | string[]>;
  payload: unknown;
}

interface WailsDispatchResponse {
  data: unknown;
  status: number;
}

export interface WailsV3DispatchBinding {
  Dispatch(request: WailsDispatchPayload): Promise<unknown> | WailsDispatchResponse;
}

/** Host-declared identity usage style for a Wails app. */
export type WailsIdentityStyle =
  | "remote"
  | "local_open"
  | "local_auth"
  | "local_switch";

/** Address, credentials and identity posture of Hestia's loopback HTTP server. */
export interface WailsConnectionInfo {
  baseUrl: string;
  apiPrefix?: string;
  apiKey?: string;
  identityStyle?: WailsIdentityStyle;
  requiresLogin?: boolean;
  supportsSwitch?: boolean;
}

export interface WailsIdentityInfo {
  identityStyle: WailsIdentityStyle;
  requiresLogin: boolean;
  supportsSwitch: boolean;
}

export interface WailsTransportConfig {
  /**
   * Generated Wails v3 binding for the Hestia service. When omitted, the
   * transport looks for `window.hestiaBindings` (handy for global setups).
   */
  bindings?: WailsV3DispatchBinding;
  baseUrl?: string;
  apiPrefix?: string;
  identityProvider?: IdentityProvider;
  onUnauthorized?: () => void;
  /**
   * Native-dialog blob transfer, implemented by the host. The SDK only depends
   * on the capability interface, so a Wails app supplies the implementation
   * (built on `@wailsio/runtime` Stream + the generated PickFile binding)
   * without adding Wails to the SDK itself.
   */
  localBlobs?: LocalBlobCapability;
  /**
   * Resolves the real Hestia HTTP server exposed by the host on loopback. When
   * set, the transport points its HTTP client at that address (and optional
   * API key) once the bindings are ready, so blob bodies, uploads and media
   * use the production server instead of the JSON binding.
   */
  connection?: () => Promise<WailsConnectionInfo> | WailsConnectionInfo;
  /**
   * Resolves a streamable URL for a stored blob. Defaults to the loopback
   * server's own blob download route, which supports HTTP Range. Hosts that
   * cannot expose an HTTP server may override this.
   */
  streamUrl?: (namespace: string, key: string) => Promise<string> | string;
}

function browserGlobal(): Record<string, any> | undefined {
  try {
    return (globalThis as any).window as Record<string, any> | undefined;
  } catch {
    return undefined;
  }
}

function findBindings(): WailsV3DispatchBinding | null {
  const candidate = browserGlobal()?.hestiaBindings;
  return candidate?.Dispatch ? candidate : null;
}

function noHttpError(): never {
  throw new SystemError({
    code: "HTTP_UNAVAILABLE",
    message: "WailsTransport needs baseUrl for path-based requests. Use dispatch() instead.",
  });
}

export class WailsTransport implements Transport<RouteName> {
  /** Optional native-dialog blob capability, supplied by the host. */
  readonly localBlobs?: LocalBlobCapability;
  private baseUrl = "";
  private apiPrefix = "";
  private init = new Once<void>({ throws: true });
  private config?: WailsTransportConfig;
  private http?: HttpTransport;
  private onUnauthorized?: () => void;
  private streamUrlResolver?: (namespace: string, key: string) => Promise<string> | string;
  private connectionInfo?: WailsConnectionInfo;

  constructor(config?: WailsTransportConfig) {
    this.config = config;
    this.baseUrl = config?.baseUrl ?? "";
    this.apiPrefix = config?.apiPrefix ?? "/api";
    this.onUnauthorized = config?.onUnauthorized;
    this.localBlobs = config?.localBlobs;
    this.streamUrlResolver = config?.streamUrl;

    // Always keep an HTTP transport. Wails serves /api from the same origin as
    // the webview, so a relative base ("") works; HTTP is required for blob
    // bodies and streamed downloads, which cannot cross JSON bindings.
    this.http = new HttpTransport<RouteName>(
      config?.baseUrl ?? "",
      this.apiPrefix,
      () => this.onUnauthorized?.(),
    );
  }

  setOnUnauthorized(cb: () => void, _provider?: IdentityProvider) {
    this.onUnauthorized = cb;
    if (!this.http) {
      this.http = new HttpTransport<RouteName>(
        this.baseUrl,
        this.apiPrefix,
        () => this.onUnauthorized?.(),
      );
    }
  }

  configure(baseUrl: string, apiPrefix: string, _provider?: IdentityProvider) {
    this.baseUrl = baseUrl;
    this.apiPrefix = apiPrefix;
    if (!this.http) {
      this.http = new HttpTransport<RouteName>(
        baseUrl,
        apiPrefix,
        () => this.onUnauthorized?.(),
      );
    }
  }

  private useConnection(info: WailsConnectionInfo): void {
    this.connectionInfo = info;
    const baseUrl = info.baseUrl?.trim();
    if (!baseUrl) return;
    const apiPrefix = info.apiPrefix || this.apiPrefix || "/api";
    const headers = info.apiKey ? { "X-Api-Key": info.apiKey } : undefined;
    this.baseUrl = baseUrl;
    this.apiPrefix = apiPrefix;
    // Rebuild rather than mutate: HttpTransport applies default headers once
    // when it creates its network client, so an API key cannot be added later.
    this.http = new HttpTransport<RouteName>(
      baseUrl,
      apiPrefix,
      () => this.onUnauthorized?.(),
      headers,
    );
  }

  private resolveBindings(): WailsV3DispatchBinding | null {
    try {
      return this.config?.bindings ?? findBindings();
    } catch {
      return null;
    }
  }

  base(): string {
    return this.baseUrl;
  }

  prefix(): string {
    return this.apiPrefix;
  }

  routeUrl(name: RouteName, args?: Record<string, string>): string {
    if (!this.http) throw noHttpError();
    return this.http.routeUrl(name, args);
  }

  async streamUrl(namespace: string, key: string): Promise<string> {
    await this.ready();
    if (this.streamUrlResolver) {
      return this.streamUrlResolver(namespace, key);
    }
    // The loopback server is the production Hestia HTTP server, so its normal
    // blob route already implements Range, conditional requests and types.
    return this.routeUrl("system:blobs:blob:download", { ns: namespace, key });
  }

  /**
   * Polls until the Wails v3 service binding is available, then points the
   * HTTP client at the host's real loopback server. Concurrent callers share
   * the single initialization attempt.
   */
  async ready(timeoutMs = 10_000): Promise<void> {
    await this.init.do(async () => {
      const startTime = Date.now();

      while (!this.resolveBindings()) {
        if (Date.now() - startTime > timeoutMs) {
          throw new SystemError({
            code: "TRANSPORT_UNAVAILABLE",
            message: `Timed out after ${timeoutMs}ms waiting for Wails v3 bindings. Pass the generated binding via WailsTransportConfig.bindings.`,
          });
        }
        await new Promise((resolve) => setTimeout(resolve, 50));
      }

      if (this.config?.connection) {
        try {
          this.useConnection(await this.config.connection());
        } catch {
          // Keep the same-origin HTTP client. A host without a loopback server
          // can still serve /api from its asset server.
        }
      }
    }, timeoutMs);
  }

  /**
   * Identity posture reported by the host. Defaults to local_open for older
   * hosts that do not yet return identity metadata.
   */
  async identityInfo(): Promise<WailsIdentityInfo> {
    await this.ready();
    const style = this.connectionInfo?.identityStyle ?? "local_open";
    return {
      identityStyle: style,
      requiresLogin: this.connectionInfo?.requiresLogin ?? style !== "local_open",
      supportsSwitch: this.connectionInfo?.supportsSwitch ?? style === "local_switch",
    };
  }

  async dispatch<T>(
    name: RouteName,
    input?: DispatchInput,
  ): Promise<HestiaResponse<T>> {
    await this.ready();

    if (
      this.http &&
      (name.startsWith("system:blobs:") ||
        input?.bodyType === "blob" ||
        input?.bodyType === "stream" ||
        input?.responseType === "blob")
    ) {
      // Blob routes carry transport headers (X-Session-ID, X-Offset, chunk
      // hashes) and raw bodies that a JSON binding cannot express. Sending the
      // whole family over HTTP keeps staged uploads working: `begin` and
      // `complete` are JSON requests, but their headers and body sizes still
      // depend on the same auth and chunking path as `chunk` and `download`.
      return this.http.dispatch<T>(name, input);
    }

    const bindings = this.resolveBindings();
    if (!bindings) {
      throw new SystemError({
        code: "TRANSPORT_UNAVAILABLE",
        message: "Wails v3 Hestia binding is unavailable.",
      });
    }

    const notify = input?.notifyAuthStateChange ?? true;
    const modifiers = { ...(input?.modifiers ?? {}) };
    if (input?.headers?.["Content-Type"]) {
      (modifiers as Record<string, string>)["content_type"] = input.headers["Content-Type"];
    }

    let resp: WailsDispatchResponse;
    try {
      const result = await bindings.Dispatch({
        name,
        arguments: input?.arguments ?? {},
        modifiers,
        payload: input?.payload ?? null,
      } as WailsDispatchPayload);
      resp = result as unknown as WailsDispatchResponse;
    } catch (err: any) {
      console.error(`[WailsTransport] dispatch "${name}" failed:`, err?.message ?? err);
      throw err instanceof SystemError
        ? err
        : new SystemError({ code: "DISPATCH_ERROR", message: err?.message ?? String(err) });
    }

    if (resp.status >= 400) {
      const errorData = (resp.data as any)?.error;
      const code = errorData?.code ?? "UNKNOWN";
      const message = errorData?.message ?? `dispatch returned status ${resp.status}`;
      console.error(`[WailsTransport] dispatch "${name}" error [${code}]: ${message}`);

      if (resp.status === 401 && notify) {
        this.init = new Once<void>({ throws: true });
        this.onUnauthorized?.();
      }

      throw new SystemError({ code, message });
    }

    return new HestiaResponse(resp.data as T, resp.status);
  }

  async check<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    await this.ready();
    if (!this.http) throw noHttpError();
    return this.http.check<T>(path, body, options);
  }

  async get<T>(
    path: string,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    await this.ready();
    if (!this.http) throw noHttpError();
    return this.http.get<T>(path, options);
  }

  async post<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    await this.ready();
    if (!this.http) throw noHttpError();
    return this.http.post<T>(path, body, options);
  }

  async patch<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    await this.ready();
    if (!this.http) throw noHttpError();
    return this.http.patch<T>(path, body, options);
  }

  async put<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    await this.ready();
    if (!this.http) throw noHttpError();
    return this.http.put<T>(path, body, options);
  }

  async delete<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    await this.ready();
    if (!this.http) throw noHttpError();
    return this.http.delete<T>(path, body, options);
  }

  async openStream(
    path: string,
    handlers: StreamHandlers,
    options?: StreamOptions,
  ): Promise<void> {
    if (!this.http) throw noHttpError();
    return this.http.openStream(path, handlers, options);
  }

  close(): void {
    this.http?.close();
  }
}
