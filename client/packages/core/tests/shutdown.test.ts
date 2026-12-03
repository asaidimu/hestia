import { afterEach, describe, expect, it, vi } from "vitest";
import { HestiaClient } from "../container";
import { HestiaResponse, HttpTransport, type Transport } from "../core/client";

function stubTransport(): Transport & { close: ReturnType<typeof vi.fn> } {
  const ok = <T>() => new HestiaResponse<T>(undefined as T, 200);
  return {
    base: () => "http://stub",
    prefix: () => "/api",
    routeUrl: (name) => name,
    ready: async () => {},
    dispatch: async () => ok(),
    get: async () => ok(),
    post: async () => ok(),
    patch: async () => ok(),
    put: async () => ok(),
    delete: async () => ok(),
    check: async () => ok(),
    openStream: async () => {},
    close: vi.fn(async () => {}) as any,
  };
}

function stubPersistence(identity: unknown) {
  return {
    set: vi.fn(async () => true),
    get: vi.fn(async () => ({ identity })),
    subscribe: vi.fn(() => () => {}),
    clear: vi.fn(async () => true),
    stats: () => ({ version: "1", id: "shutdown-test" }),
    close: vi.fn(async () => {}),
  };
}

afterEach(() => vi.restoreAllMocks());

describe("HestiaClient.close() (o43rr0)", () => {
  it("releases the heartbeat, auth channel, transport and persistence", async () => {
    const closeChannel = vi.spyOn(BroadcastChannel.prototype, "close");
    const transport = stubTransport();
    const persistence = stubPersistence({
      id: "u1",
      email: "u1@test.local",
      roles: [],
      permissions: [],
    });
    const c = new HestiaClient({
      baseUrl: "http://stub",
      transport,
      persistence: persistence as any,
    });

    // A restored identity auto-starts the refed heartbeat timer.
    await vi.waitFor(() => expect((c as any).heartbeatTimer).toBeDefined());

    await c.close();

    expect((c as any).heartbeatTimer).toBeUndefined();
    expect(closeChannel).toHaveBeenCalled();
    expect(transport.close).toHaveBeenCalledTimes(1);
    expect(persistence.close).toHaveBeenCalledTimes(1);
  });

  it("is idempotent", async () => {
    const transport = stubTransport();
    const persistence = stubPersistence(null);
    const c = new HestiaClient({
      baseUrl: "http://stub",
      transport,
      persistence: persistence as any,
    });

    const first = c.close();
    expect(c.close()).toBe(first);
    await Promise.all([first, c.close()]);

    expect(transport.close).toHaveBeenCalledTimes(1);
    expect(persistence.close).toHaveBeenCalledTimes(1);
  });
});

describe("HttpTransport.close()", () => {
  it("aborts streams it owns", async () => {
    const originalFetch = globalThis.fetch;
    let capturedSignal: AbortSignal | undefined;
    globalThis.fetch = vi.fn(async (_url: any, init: any) => {
      capturedSignal = init?.signal;
      const body = new ReadableStream({
        start(controller) {
          init?.signal?.addEventListener("abort", () => {
            controller.error(new DOMException("Aborted", "AbortError"));
          });
        },
      });
      return new Response(body, {
        status: 200,
        headers: { "Content-Type": "text/event-stream" },
      });
    }) as any;

    try {
      const transport = new HttpTransport("http://stub", "/api");
      const onClose = vi.fn();
      const pending = transport.openStream("/stream", {
        onMessage: () => {},
        onClose,
      });
      await vi.waitFor(() => expect(capturedSignal).toBeDefined());

      transport.close();

      expect(capturedSignal?.aborted).toBe(true);
      await pending;
      expect(onClose).toHaveBeenCalledTimes(1);
    } finally {
      globalThis.fetch = originalFetch;
    }
  });
});
