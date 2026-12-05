import { afterEach, describe, expect, it, vi } from "vitest";
import { SystemError } from "@asaidimu/utils-error";

const callByName = vi.hoisted(() => vi.fn());

vi.mock("@wailsio/runtime", () => ({
  Call: { ByName: callByName },
  JSONStream: vi.fn(),
}));

import { createWailsClient } from "../wails/index";

const SERVICE = "github.com/asaidimu/hestia/utils/wails.V3Service";

const USER = {
  _id_: "user-1",
  email: "teller@test.local",
  name: "Teller",
};

function connection(identityStyle: string, supportsSwitch: boolean) {
  return {
    baseUrl: "http://127.0.0.1:4321",
    apiPrefix: "/api",
    identityStyle,
    requiresLogin: identityStyle !== "local_open",
    supportsSwitch,
  };
}

describe("WailsClient identity helpers", () => {
  afterEach(() => {
    callByName.mockReset();
  });

  it("rejects switchUser when the host does not support switching", async () => {
    callByName.mockImplementation(async (name: string) => {
      if (name === `${SERVICE}.Connection`) {
        return connection("local_auth", false);
      }
      throw new Error(`unexpected binding call ${name}`);
    });

    const client = createWailsClient({ service: SERVICE });
    await expect(client.switchUser("next@test.local", "secret")).rejects.toMatchObject({
      code: "USER_SWITCH_DISABLED",
    });
  });

  it("switches users and adopts the replacement session", async () => {
    callByName.mockImplementation(async (name: string) => {
      if (name === `${SERVICE}.Connection`) {
        return connection("local_switch", true);
      }
      if (name === `${SERVICE}.SwitchUser`) {
        return { user: USER };
      }
      if (name === `${SERVICE}.Dispatch`) {
        return { status: 200, data: { data: { user: USER, expires_at: 1_800_000_000 } } };
      }
      throw new Error(`unexpected binding call ${name}`);
    });

    const client = createWailsClient({ service: SERVICE });
    const session = await client.switchUser("next@test.local", "secret");

    expect(callByName).toHaveBeenCalledWith(`${SERVICE}.SwitchUser`, "next@test.local", "secret");
    expect(session).toEqual({ user: USER, expires_at: 1_800_000_000 });
    await expect(client.identityInfo()).resolves.toEqual({
      identityStyle: "local_switch",
      requiresLogin: true,
      supportsSwitch: true,
    });
  });

  it("surfaces a switch that produced no session", async () => {
    callByName.mockImplementation(async (name: string) => {
      if (name === `${SERVICE}.Connection`) {
        return connection("local_switch", true);
      }
      if (name === `${SERVICE}.SwitchUser`) {
        return {};
      }
      if (name === `${SERVICE}.Dispatch`) {
        return { status: 401, data: { error: { code: "UNAUTHORIZED", message: "no session" } } };
      }
      throw new Error(`unexpected binding call ${name}`);
    });

    const client = createWailsClient({ service: SERVICE });
    await expect(client.switchUser("next@test.local", "secret")).rejects.toBeInstanceOf(SystemError);
  });
});
