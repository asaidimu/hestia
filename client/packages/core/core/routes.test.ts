import { describe, expect, it, vi, beforeEach } from "vitest"
import { HttpTransport } from "./client"
import { HestiaClient } from "../container"
import { ROUTE_TABLE, type RouteName } from "./routes.gen"

vi.mock("@asaidimu/network-client", () => {
  const mockRaw = {
    get: vi.fn(),
    post: vi.fn(),
    patch: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  }
  return {
    createNetworkClient: vi.fn(() => mockRaw),
  }
})

import { createNetworkClient } from "@asaidimu/network-client"
import type { ApiResponse } from "@asaidimu/network-client"

function okResponse(data: unknown): ApiResponse<unknown> {
  return { success: true, status: 200, data, raw: new Response(), headers: new Headers() }
}

function fillArgs(spec: { route: string; arguments: readonly string[] }): Record<string, string> {
  const args: Record<string, string> = {}
  for (const a of spec.arguments) {
    // Greedy params ({a*}) span segments — give them a slashed value so the
    // test exercises multi-segment substitution.
    args[a] = spec.route.includes(`{${a}*}`) ? `arg:${a}/sub` : `arg:${a}`
  }
  return args
}

function expectedPath(spec: { route: string; arguments: readonly string[] }): string {
  const substituted = spec.route.replace(/\{(\w+)(\*)?\}/g, (_: string, key: string, greedy: string) => {
    const value = greedy ? `arg:${key}/sub` : `arg:${key}`
    return greedy ? value.split("/").map(encodeURIComponent).join("/") : encodeURIComponent(value)
  })
  return `api${substituted}`
}

const METHOD_TO_RAW = { GET: "get", POST: "post", PATCH: "patch", PUT: "put", DELETE: "delete" } as const

describe("ROUTE_TABLE dispatch coverage", () => {
  let raw: any

  beforeEach(() => {
    const client = new HttpTransport("http://test.local", "/api")
    const mock = (createNetworkClient as ReturnType<typeof vi.fn>).mock
    raw = mock.results[mock.results.length - 1]!.value
    vi.clearAllMocks()
  })

  for (const [name, spec] of Object.entries(ROUTE_TABLE)) {
    it(`dispatch "${name}" uses ${spec.method} on ${spec.route}`, async () => {
      const client = new HttpTransport("http://test.local", "/api")
      const mock = (createNetworkClient as ReturnType<typeof vi.fn>).mock
      raw = mock.results[mock.results.length - 1]!.value
      vi.clearAllMocks()

      const method = METHOD_TO_RAW[spec.method as keyof typeof METHOD_TO_RAW]
      raw[method].mockResolvedValueOnce(okResponse({ data: {} }))

      await client.dispatch(name as any, { arguments: fillArgs(spec) })

      expect(raw[method]).toHaveBeenCalledTimes(1)
      const [path] = raw[method].mock.calls[0] as [string]
      expect(path).toBe(expectedPath(spec))
    })
  }
})

describe("HttpTransport extra routes", () => {
  const extraRoutes = {
    "shop:orders:order:get": {
      method: "GET",
      route: "/shop/orders/order/get/{order_id}",
      arguments: ["order_id"],
    },
  } as const
  type ExtraRouteName = keyof typeof extraRoutes

  it("dispatches and resolves URLs for both core and extension routes", async () => {
    const client = new HttpTransport<RouteName | ExtraRouteName>(
      "http://test.local",
      "/api",
      undefined,
      undefined,
      extraRoutes,
    )
    const mock = (createNetworkClient as ReturnType<typeof vi.fn>).mock
    const raw = mock.results[mock.results.length - 1]!.value
    vi.clearAllMocks()
    raw.get.mockResolvedValueOnce(okResponse({ id: "42" }))

    await client.dispatch("shop:orders:order:get", { arguments: { order_id: "42" } })

    expect(raw.get).toHaveBeenCalledTimes(1)
    expect(raw.get.mock.calls[0]![0]).toBe("api/shop/orders/order/get/42")
    expect(client.routeUrl("shop:orders:order:get", { order_id: "a b" })).toBe(
      "http://test.local/api/shop/orders/order/get/a%20b",
    )
    expect(client.routeUrl("system:core:heartbeat")).toBe(
      "http://test.local/api/system/core/heartbeat",
    )
  })

  it("throws ROUTE_NOT_FOUND for an unregistered route", async () => {
    const client = new HttpTransport("http://test.local", "/api")
    await expect(
      client.dispatch("shop:orders:order:missing" as RouteName),
    ).rejects.toMatchObject({ code: "ROUTE_NOT_FOUND" })
  })


  it("HestiaClient.dispatch delegates typed extension routes to its transport", async () => {
    const transport = new HttpTransport<RouteName | ExtraRouteName>(
      "http://test.local",
      "/api",
      undefined,
      undefined,
      extraRoutes,
    )
    const mock = (createNetworkClient as ReturnType<typeof vi.fn>).mock
    const raw = mock.results[mock.results.length - 1]!.value
    vi.clearAllMocks()
    raw.get.mockResolvedValueOnce(okResponse({ id: "42" }))

    const api = new HestiaClient<RouteName | ExtraRouteName>({
      baseUrl: "http://test.local",
      transport,
      autoHeartbeat: false,
    })
    try {
      const res = await api.dispatch<{ id: string }>("shop:orders:order:get", {
        arguments: { order_id: "42" },
      })
      expect(res.data).toEqual({ id: "42" })
      expect(raw.get).toHaveBeenCalledTimes(1)
      expect(raw.get.mock.calls[0]![0]).toBe("api/shop/orders/order/get/42")
    } finally {
      await api.close()
    }
  })

  it("fails fast when an extra route shadows a built-in route", () => {
    expect(
      () =>
        new HttpTransport<string>(
          "http://test.local",
          "/api",
          undefined,
          undefined,
          {
            "system:core:heartbeat": {
              method: "GET",
              route: "/hijacked",
              arguments: [],
            },
          },
        ),
    ).toThrow(/already defined by the built-in route table/)
  })
})
