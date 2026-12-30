import {
  createNetworkClient,
  type NetworkClient,
  type ApiResponse,
} from "@asaidimu/network-client";
import { SystemError } from "@asaidimu/utils-error";
import { parseErrorBody, toSystemError } from "./errors";
import type { UserIdentity } from "../system/users/types";
import { ROUTE_TABLE, type RouteName } from "./routes.gen";

export interface IdentityProvider {
  identity(): UserIdentity | null;
  setIdentity(id: UserIdentity | null): Promise<void>;
  clear(): Promise<void>;
}

export class HestiaResponse<T> {
  constructor(
    public readonly data: T,
    public readonly status: number,
  ) {}
}

type HttpMethod = "GET" | "POST" | "PATCH" | "DELETE" | "PUT";
type BodyType = "json" | "form" | "text" | "blob" | "stream" | "auto";
type ResponseType =
  | "json"
  | "text"
  | "blob"
  | "arrayBuffer"
  | "formData"
  | "auto";

export interface RequestOptions {
  headers?: Record<string, string>;
  responseType?: ResponseType;
  bodyType?: BodyType;
  signal?: AbortSignal;
}

export interface RouteDoc {
  readonly method: string;
  readonly route: string;
  readonly arguments: readonly string[];
}

export type RouteTable<R extends string = string> = Readonly<Record<R, RouteDoc>>;

export interface StreamHandlers {
  onMessage: (data: string) => void;
  onError?: (err: Error) => void;
  onOpen?: () => void;
  onClose?: () => void;
}

export interface StreamOptions {
  headers?: Record<string, string>;
  signal?: AbortSignal;
  /**
   * Fetch credentials mode for the stream request. Defaults to the browser's
   * `same-origin`, which is enough for cookie sessions served from the same
   * origin. Set `"include"` for credentialed cross-origin streams (the server
   * must also allow credentials for that origin).
   */
  credentials?: "omit" | "same-origin" | "include";
}

export interface DispatchInput {
  arguments?: Record<string, string>;
  modifiers?: Record<string, string | string[]>;
  payload?: unknown;
  headers?: Record<string, string>;
  responseType?: ResponseType;
  bodyType?: BodyType;
  signal?: AbortSignal;
  notifyAuthStateChange?: boolean;
}

// @note #pfdc4p issue : Extension-generated routes cannot be passed to the client
// @status resolved
// Downstream implementations that provide their own modules and registrations
// have no way to generate or extend the route table. As a result, each
// implementer is forced to build their own client implementation.
// This is also related to code generation in the hestia CLI.
// Ideally, downstream users should be able to generate their own routes,
// classes, and/or stores from their own (non-core) modules, and the hestia
// client should be able to accept those definitions.
// Resolved: HttpTransport accepts an optional extraRoutes table (5th constructor arg), the route-table builder/renderers live in core/runtime/route, and hestia generate routes emits extension APP_ROUTES from the project's generated module registry. Shadowing a built-in route fails fast with ROUTE_TABLE_COLLISION.

export interface Transport<R extends string = RouteName> {
  base(): string;
  prefix(): string;
  routeUrl(name: R, args?: Record<string, string>): string;

  /**
   * A URL a native media element can stream from with HTTP Range support.
   * Desktop hosts implement this when their app scheme is not understood by
   * the platform media backend (e.g. WebKitGTK/GStreamer). Browser transports
   * leave it undefined and callers use routeUrl().
   */
  streamUrl?(namespace: string, key: string): Promise<string>;

  ready(): Promise<void>;

  dispatch<T>(name: R, input?: DispatchInput): Promise<HestiaResponse<T>>;

  get<T>(path: string, options?: RequestOptions): Promise<HestiaResponse<T>>;
  post<T>(path: string, body?: unknown, options?: RequestOptions): Promise<HestiaResponse<T>>;
  patch<T>(path: string, body?: unknown, options?: RequestOptions): Promise<HestiaResponse<T>>;
  put<T>(path: string, body?: unknown, options?: RequestOptions): Promise<HestiaResponse<T>>;
  delete<T>(path: string, body?: unknown, options?: RequestOptions): Promise<HestiaResponse<T>>;
  check<T>(path: string, body?: unknown, options?: RequestOptions): Promise<HestiaResponse<T>>;
  openStream(path: string, handlers: StreamHandlers, options?: StreamOptions): Promise<void>;
  /** Release any long-lived handles owned by the transport (e.g. streams). */
  close?(): void | Promise<void>;
}

export class HttpTransport<R extends string = RouteName> implements Transport<R> {
  private raw: NetworkClient;
  private streams = new Set<AbortController>();
  private readonly routeTable: Readonly<Record<string, RouteDoc>>;

  constructor(
    private baseUrl: string,
    private apiPrefix: string,
    private onAuthStateChanged?: () => void,
    private defaultHeaders?: Record<string, string>,
    extraRoutes?: Partial<RouteTable<Exclude<R, RouteName>>>,
  ) {
    if (extraRoutes) {
      for (const key of Object.keys(extraRoutes)) {
        if (Object.prototype.hasOwnProperty.call(ROUTE_TABLE, key)) {
          throw new SystemError({
            code: "ROUTE_TABLE_COLLISION",
            message: `Route "${key}" is already defined by the built-in route table`,
          });
        }
      }
    }
    this.routeTable = extraRoutes
      ? ({ ...ROUTE_TABLE, ...extraRoutes } as Readonly<Record<string, RouteDoc>>)
      : (ROUTE_TABLE as Readonly<Record<string, RouteDoc>>);
    this.raw = createNetworkClient({
      baseUrl,
      defaultResponseType: "json",
      defaultBodyType: "json",
      ...(this.defaultHeaders ? { defaultHeaders: this.defaultHeaders } : {}),
    });
  }

  private substituteArgs(route: string, args: Record<string, string>): string {
    return route.replace(/\{(\w+)(\*)?\}/g, (_, key, greedy) => {
      if (!args[key]) return `{${key}}`;
      // Greedy params ({key*}) span segments: encode per segment so the
      // embedded slashes survive, matching server-side greedy matching.
      if (greedy) return args[key].split("/").map(encodeURIComponent).join("/");
      return encodeURIComponent(args[key]);
    });
  }

  async dispatch<T>(name: R, input?: DispatchInput): Promise<HestiaResponse<T>> {
    const entry = this.routeTable[name];

    if (!entry) {
      throw new SystemError({
        code: "ROUTE_NOT_FOUND",
        message: `No registered route for handler: ${name}`,
      });
    }

    const path = this.substituteArgs(entry.route, input?.arguments ?? {});
    const method = entry.method as HttpMethod;
    const options: RequestOptions = {};
    const notifyAuthStateChange = input?.notifyAuthStateChange ?? true;

    if (input?.headers) options.headers = input.headers;
    if (input?.responseType) options.responseType = input.responseType;
    if (input?.bodyType) options.bodyType = input.bodyType;
    if (input?.signal) options.signal = input.signal;

    if (input?.modifiers) {
      const qs = Object.entries(input.modifiers)
        .flatMap(([k, v]) => {
          const vals = Array.isArray(v) ? v : [v];
          return vals.map((vv) => `${encodeURIComponent(k)}=${encodeURIComponent(vv)}`);
        })
        .join("&");
      if (qs) {
        const sep = path.includes("?") ? "&" : "?";
        return this.request<T>(method, `${path}${sep}${qs}`, input?.payload, options, notifyAuthStateChange);
      }
    }

    return this.request<T>(method, path, input?.payload, options, notifyAuthStateChange);
  }

  routeUrl(name: R, args?: Record<string, string>): string {
    const entry = this.routeTable[name];
    if (!entry) {
      throw new SystemError({
        code: "ROUTE_NOT_FOUND",
        message: `No registered route for handler: ${name}`,
      });
    }
    const base = this.baseUrl.replace(/\/+$/, "");
    const path = this.canonicalPath(this.substituteArgs(entry.route, args ?? {}));
    return `${base}/${path}`;
  }

  base() {
    return this.baseUrl;
  }

  prefix(): string {
    return this.apiPrefix;
  }

  async ready(): Promise<void> {
    return;
  }

  private canonicalPath(path: string): string {
    let cleanPath = path.replace(/^\/+/, "");

    if (this.apiPrefix) {
      const cleanPrefix = this.apiPrefix.replace(/^\/+/, "");

      const prefixRegex = new RegExp(`^${cleanPrefix}/?`);
      cleanPath = cleanPath.replace(prefixRegex, "");

      return `${cleanPrefix}/${cleanPath}`;
    }

    return cleanPath;
  }

  private async request<T>(
    method: HttpMethod,
    path: string,
    body?: unknown,
    options?: RequestOptions,
    notifyAuthStateChange = false,
  ): Promise<HestiaResponse<T>> {
    const fullPath = this.canonicalPath(path);

    const opts: any = {};
    if (options?.headers) opts.headers = { ...options.headers };
    if (options?.responseType) opts.responseType = options.responseType;
    if (options?.bodyType) opts.bodyType = options.bodyType;
    if (options?.signal) opts.signal = options.signal;

    if (!opts.headers) opts.headers = {};

    let res: ApiResponse<T>;

    if (method === "GET") {
      res = await this.raw.get<T>(fullPath, opts);
    } else {
      const bodyOpts = options?.bodyType
        ? { type: options.bodyType as BodyType }
        : undefined;
      res = (await (this.raw as any)[method.toLowerCase()](
        fullPath,
        body,
        opts,
        bodyOpts,
      )) as ApiResponse<T>;
    }

    if (res.success || res.status === 204) {
      return new HestiaResponse(res.data as T, res.status);
    }

    if (res.status === 401 && notifyAuthStateChange) {
      this.onAuthStateChanged?.();
    }

    const errorBody = res.raw ? await parseErrorBody(res.raw) : null;
    throw toSystemError(res, errorBody);
  }

  async check<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    return this.request<T>("POST", `${path}/check`, body, options);
  }

  async get<T>(
    path: string,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    return this.request<T>("GET", path, undefined, options);
  }

  async post<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    return this.request<T>("POST", path, body, options);
  }

  async patch<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    return this.request<T>("PATCH", path, body, options);
  }

  async put<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    return this.request<T>("PUT", path, body, options);
  }

  async delete<T>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HestiaResponse<T>> {
    return this.request<T>("DELETE", path, body, options);
  }

  async openStream(
    path: string,
    handlers: StreamHandlers,
    options?: StreamOptions,
  ): Promise<void> {
    // Track every stream with an internal controller so close() can abort
    // them even when the caller did not keep the signal it passed in.
    const controller = new AbortController();
    const signal = options?.signal
      ? AbortSignal.any([controller.signal, options.signal])
      : controller.signal;
    this.streams.add(controller);

    try {
      const headers: Record<string, string> = {
        Accept: "text/event-stream",
        // Streams bypass `raw`, so the transport-level headers (notably the
        // API key) must be applied here explicitly.
        ...(this.defaultHeaders ?? {}),
        ...(options?.headers ?? {}),
      };

      const url = `${this.baseUrl.replace(/\/+$/, "")}/${this.canonicalPath(path)}`;

      let response: Response;
      try {
        response = await fetch(url, {
          method: "GET",
          headers,
          credentials: options?.credentials ?? "same-origin",
          signal,
        });
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          handlers.onClose?.();
          return;
        }
        handlers.onError?.(err instanceof Error ? err : new Error(String(err)));
        return;
      }

      if (!response.ok || !response.body) {
        handlers.onError?.(
          new Error(`Stream request failed with status ${response.status}`),
        );
        return;
      }

      handlers.onOpen?.();

      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";

      try {
        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });

          let separatorIndex = buffer.indexOf("\n\n");
          while (separatorIndex !== -1) {
            const rawEvent = buffer.slice(0, separatorIndex);
            buffer = buffer.slice(separatorIndex + 2);

            const dataLines = rawEvent
              .split("\n")
              .filter((line) => line.startsWith("data:"))
              .map((line) => line.slice(5).trim());

            if (dataLines.length > 0) {
              handlers.onMessage(dataLines.join("\n"));
            }

            separatorIndex = buffer.indexOf("\n\n");
          }
        }
      } catch (err) {
        if (!(err instanceof Error && err.name === "AbortError")) {
          handlers.onError?.(
            err instanceof Error ? err : new Error(String(err)),
          );
        }
      } finally {
        handlers.onClose?.();
      }
    } finally {
      this.streams.delete(controller);
    }
  }

  close(): void {
    for (const controller of this.streams) controller.abort();
  }
}

// Backward compatibility alias
export const HestiaNetworkClient = HttpTransport;
export type HestiaNetworkClient = HttpTransport;
