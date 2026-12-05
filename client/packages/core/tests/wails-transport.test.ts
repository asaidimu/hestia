import { describe, expect, it, vi, afterEach } from "vitest"
import { WailsTransport } from "../core/wails-transport"
import type { IdentityProvider } from "../core/client"
import { SystemError } from "@asaidimu/utils-error"

function makeProvider(): IdentityProvider {
  return {
    identity: () => null,
    setIdentity: vi.fn(),
    clear: vi.fn(),
  }
}

function mockDispatch(result: { status: number; data?: unknown }) {
  return vi.fn().mockResolvedValue(result)
}

describe("WailsTransport v3 bindings", () => {
  afterEach(() => {
    vi.restoreAllMocks()
    delete (globalThis as any).window
  })

  it("uses injected v3 dispatch bindings", async () => {
    const dispatch = mockDispatch({ status: 200, data: { data: { ok: true } } })
    const t = new WailsTransport({
      bindings: { Dispatch: dispatch },
    })
    await t.ready()

    const result = await t.dispatch("system:core:heartbeat")

    expect(dispatch).toHaveBeenCalledWith({
      name: "system:core:heartbeat",
      arguments: {},
      modifiers: {},
      payload: null,
    })
    expect(result.status).toBe(200)
  })

  it("discovers bindings from window.hestiaBindings", async () => {
    const dispatch = mockDispatch({ status: 200, data: {} })
    ;(globalThis as any).window = { hestiaBindings: { Dispatch: dispatch } }
    const t = new WailsTransport()
    await t.ready()
    await t.dispatch("system:core:heartbeat")
    expect(dispatch).toHaveBeenCalledOnce()
  })

  it("times out when no v3 binding is available", async () => {
    const t = new WailsTransport()
    await expect(t.ready(50)).rejects.toThrow(SystemError)
  })

  it("routes blob operations over HTTP so transport headers survive", async () => {
    const dispatch = mockDispatch({ status: 200, data: {} })
    const httpDispatch = vi.fn().mockResolvedValue({ status: 200, data: {} })
    const t = new WailsTransport({ bindings: { Dispatch: dispatch } })
    ;(t as any).http = { dispatch: httpDispatch }
    await t.ready()

    await t.dispatch("system:blobs:blob:begin", {
      arguments: { ns: "audio" },
      payload: { key: "tracks/x.wav", size: 1024 },
    })

    expect(httpDispatch).toHaveBeenCalledOnce()
    expect(dispatch).not.toHaveBeenCalled()
  })
})

describe("WailsTransport identity metadata", () => {
  afterEach(() => {
    vi.restoreAllMocks()
    delete (globalThis as any).window
  })

  it("reports the host-declared local_switch posture", async () => {
    const dispatch = mockDispatch({ status: 200, data: {} })
    const t = new WailsTransport({
      bindings: { Dispatch: dispatch },
      connection: () => ({
        baseUrl: "http://127.0.0.1:4321",
        identityStyle: "local_switch",
        requiresLogin: true,
        supportsSwitch: true,
      }),
    })

    await expect(t.identityInfo()).resolves.toEqual({
      identityStyle: "local_switch",
      requiresLogin: true,
      supportsSwitch: true,
    })
    expect(t.base()).toBe("http://127.0.0.1:4321")
  })

  it("reports local_auth as login-required without switching", async () => {
    const t = new WailsTransport({
      bindings: { Dispatch: mockDispatch({ status: 200, data: {} }) },
      connection: () => ({
        baseUrl: "http://127.0.0.1:4321",
        identityStyle: "local_auth",
        requiresLogin: true,
        supportsSwitch: false,
      }),
    })

    await expect(t.identityInfo()).resolves.toEqual({
      identityStyle: "local_auth",
      requiresLogin: true,
      supportsSwitch: false,
    })
  })

  it("defaults older hosts without identity metadata to local_open", async () => {
    const t = new WailsTransport({
      bindings: { Dispatch: mockDispatch({ status: 200, data: {} }) },
      connection: () => ({ baseUrl: "http://127.0.0.1:4321" }),
    })

    await expect(t.identityInfo()).resolves.toEqual({
      identityStyle: "local_open",
      requiresLogin: false,
      supportsSwitch: false,
    })
  })
})

describe("WailsTransport notifyAuthStateChange", () => {
  afterEach(() => {
    vi.restoreAllMocks()
    delete (globalThis as any).window
  })

  it("calls onUnauthorized on 401 by default", async () => {
    const dispatch = mockDispatch({ status: 401 })
    const onUnauthorized = vi.fn()
    const t = new WailsTransport({
      bindings: { Dispatch: dispatch },
      baseUrl: "http://test.local",
      apiPrefix: "/api",
      identityProvider: makeProvider(),
      onUnauthorized,
    })
    await t.ready()

    await expect(t.dispatch("system:core:heartbeat")).rejects.toThrow(SystemError)

    expect(onUnauthorized).toHaveBeenCalledTimes(1)
  })

  it("suppresses onUnauthorized when notifyAuthStateChange is false", async () => {
    const dispatch = mockDispatch({ status: 401 })
    const onUnauthorized = vi.fn()
    const t = new WailsTransport({
      bindings: { Dispatch: dispatch },
      baseUrl: "http://test.local",
      apiPrefix: "/api",
      identityProvider: makeProvider(),
      onUnauthorized,
    })
    await t.ready()

    await expect(
      t.dispatch("system:core:heartbeat", { notifyAuthStateChange: false }),
    ).rejects.toThrow(SystemError)

    expect(onUnauthorized).not.toHaveBeenCalled()
  })

  it("does not call onUnauthorized on non-401 errors", async () => {
    const dispatch = mockDispatch({
      status: 500,
      data: { error: { code: "INTERNAL", message: "fail" } },
    })
    const onUnauthorized = vi.fn()
    const t = new WailsTransport({
      bindings: { Dispatch: dispatch },
      identityProvider: makeProvider(),
      onUnauthorized,
    })
    await t.ready()

    await expect(t.dispatch("system:core:heartbeat")).rejects.toThrow(SystemError)

    expect(onUnauthorized).not.toHaveBeenCalled()
  })
})
