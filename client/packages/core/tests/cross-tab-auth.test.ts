import { afterEach, describe, expect, it, vi } from "vitest"
import { SystemError } from "@asaidimu/utils-error"
import { HestiaClient } from "../container"
import {
  HestiaResponse,
  type DispatchInput,
  type RequestOptions,
  type StreamHandlers,
  type StreamOptions,
  type Transport,
} from "../core/client"
import type { UserIdentity } from "../system/users/types"

const user = { _id_: "u1", email: "admin@test.local" } as UserIdentity

function unauthorized(): SystemError {
  return new SystemError({ code: "UNAUTHORIZED", message: "no active session" })
}

/**
 * Minimal transport whose dispatch is scripted per message and that notifies
 * the container's 401 handler the way HttpTransport/WailsTransport do.
 */
class FakeTransport implements Transport {
  onUnauthorized?: () => void
  /** Session currently on the "server". */
  live = true
  /** Status code returned for the heartbeat probe. */
  heartbeatStatus = 401
  sessionChecks = 0

  base() {
    return "http://localhost:8070"
  }
  prefix() {
    return "/api"
  }
  routeUrl() {
    return "/api/route"
  }
  async ready() {}

  async dispatch<T>(name: string, _input?: DispatchInput): Promise<HestiaResponse<T>> {
    if (name === "system:auth:session:create") {
      return new HestiaResponse({ data: { user } } as unknown as T, 200)
    }
    if (name === "system:auth:session:get") {
      this.sessionChecks++
      if (!this.live) throw unauthorized()
      return new HestiaResponse({ data: { user } } as unknown as T, 200)
    }
    if (name === "system:core:heartbeat") {
      if (this.heartbeatStatus === 401) {
        this.onUnauthorized?.()
        throw unauthorized()
      }
      return new HestiaResponse({} as T, 200)
    }
    return new HestiaResponse({} as T, 200)
  }

  async get<T>(path: string, options?: RequestOptions) {
    return this.dispatch<T>(path, options as DispatchInput)
  }
  async post<T>(path: string, body?: unknown) {
    return this.dispatch<T>(path, { payload: body })
  }
  async patch<T>(path: string, body?: unknown) {
    return this.dispatch<T>(path, { payload: body })
  }
  async put<T>(path: string, body?: unknown) {
    return this.dispatch<T>(path, { payload: body })
  }
  async delete<T>(path: string) {
    return this.dispatch<T>(path)
  }
  async check<T>(path: string) {
    return this.dispatch<T>(path)
  }
  async openStream(_path: string, _handlers: StreamHandlers, _options?: StreamOptions) {}
  close() {}
}

function makeClient(transport: FakeTransport) {
  return new HestiaClient({
    baseUrl: transport.base(),
    transport,
    autoHeartbeat: false,
  })
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0))

describe("cross-tab 401 handling", () => {
  let client: HestiaClient | undefined

  afterEach(async () => {
    await client?.close()
    client = undefined
    vi.restoreAllMocks()
  })

  it("keeps the persisted identity when the server still has a session", async () => {
    const transport = new FakeTransport()
    client = makeClient(transport)
    transport.onUnauthorized = () => (client as any).handleUnauthorized()

    await client.auth.login("admin@test.local", "password123")
    expect(client.store.get().identity).toEqual(user)

    // A request lost a cookie race (another tab rotated it): the 401 must not
    // wipe the identity when the server still confirms the session.
    await expect(client.client.dispatch("system:core:heartbeat")).rejects.toThrow()
    await flush()

    expect(transport.sessionChecks).toBe(1)
    expect(client.store.get().identity).toEqual(user)
  })

  it("clears the identity when the session check also says there is none", async () => {
    const transport = new FakeTransport()
    client = makeClient(transport)
    transport.onUnauthorized = () => (client as any).handleUnauthorized()

    await client.auth.login("admin@test.local", "password123")
    transport.live = false

    await expect(client.client.dispatch("system:core:heartbeat")).rejects.toThrow()
    await flush()

    expect(client.store.get().identity).toBeNull()
  })

  it("deduplicates a burst of 401s into a single session check", async () => {
    const transport = new FakeTransport()
    client = makeClient(transport)
    transport.onUnauthorized = () => (client as any).handleUnauthorized()

    await client.auth.login("admin@test.local", "password123")

    await Promise.all([
      expect(client.client.dispatch("system:core:heartbeat")).rejects.toThrow(),
      expect(client.client.dispatch("system:core:heartbeat")).rejects.toThrow(),
      expect(client.client.dispatch("system:core:heartbeat")).rejects.toThrow(),
    ])
    await flush()

    expect(transport.sessionChecks).toBe(1)
    expect(client.store.get().identity).toEqual(user)
  })
})
