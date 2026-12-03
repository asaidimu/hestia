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

  constructor(config?: WailsTransportConfig) {
    this.config = config;
    this.baseUrl = config?.baseUrl ?? "";
    this.apiPrefix = config?.apiPrefix ?? "/api";
    this.onUnauthorized = config?.onUnauthorized;
    this.localBlobs = config?.localBlobs;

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

  /**
   * Polls until the Wails v3 service binding is available. Concurrent callers
   * share the single initialization attempt.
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
    }, timeoutMs);
  }

  async dispatch<T>(
    name: RouteName,
    input?: DispatchInput,
  ): Promise<HestiaResponse<T>> {
    await this.ready();

    if (
      this.http &&
      (input?.bodyType === "blob" ||
        input?.bodyType === "stream" ||
        input?.responseType === "blob")
    ) {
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
