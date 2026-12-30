import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { DatabaseConnection, createEphemeralStore } from "@asaidimu/utils-database";
import { collectionSchema, makeClient, uniqueId } from "../tests/helpers";
import { DatabaseSyncLocalStore } from "./local-store";
import { SyncEngine } from "./engine";
import { HestiaCollectionRemote } from "./hestia-remote";

describe("SyncEngine + DatabaseSyncLocalStore (utils-database) — E2E", () => {
  const container = makeClient();
  const collName = uniqueId("e2e_sync");
  let db: Awaited<ReturnType<typeof DatabaseConnection>>;
  let local: DatabaseSyncLocalStore;
  let sync: SyncEngine;

  beforeAll(async () => {
    await container.collections.create({ data: { schema: collectionSchema(collName) } });
    db = await DatabaseConnection(
      { database: `hestia-sync-${Date.now()}` },
      (config) => createEphemeralStore(config),
    );
    local = await DatabaseSyncLocalStore.open(db);
    sync = new SyncEngine(local, new HestiaCollectionRemote(container.client));
    sync.track(collName);
  });

  afterAll(async () => {
    await container.collections.delete(collName).catch(() => {});
    db.close();
  });

  it("pushes an offline create, reconciles the server ID, and pulls it back", async () => {
    const created = await sync.create(collName, { title: "offline" });
    expect((sync.getStatus()).pendingOps).toBe(1);
    expect((await local.peekOutbox())[0]?.docId).toBe(created._id_);

    await sync.push();

    const docs = await local.listLocal(collName);
    expect(docs).toHaveLength(1);
    expect(docs[0]!.title).toBe("offline");
    expect(docs[0]!._id_).not.toBe(created._id_); // server-assigned ID reconciled
    expect((sync.getStatus()).pendingOps).toBe(0);

    const remote = await container.collection<{ title: string }>(collName).read(docs[0]!._id_);
    expect(remote?.title).toBe("offline");

    await sync.pull();
    expect(await local.listLocal(collName)).toHaveLength(1); // no duplicate on re-pull
  });

  it("pushes a local update and refreshes the local document", async () => {
    const [before] = await local.listLocal(collName);
    expect(before).toBeDefined();
    await sync.update(collName, before!._id_, { title: "updated offline" });
    expect((sync.getStatus()).pendingOps).toBe(1);

    await sync.syncOnce();

    const [after] = await local.listLocal(collName);
    expect(after).toBeDefined();
    expect(after!.title).toBe("updated offline");
    expect(after!._metadata_.version).toBeGreaterThan(before!._metadata_.version ?? 0);
    expect((sync.getStatus()).pendingOps).toBe(0);

    const remote = await container.collection<{ title: string }>(collName).read(after!._id_);
    expect(remote?.title).toBe("updated offline");
  });

  it("hydrates documents created directly on the server via pull", async () => {
    const direct = await container.collection<{ title: string }>(collName).create({
      data: { title: "server-only" },
    });

    await sync.pull();

    const docs = await local.listLocal(collName);
    expect(docs.some((d) => d._id_ === direct!._id_ && d.title === "server-only")).toBe(true);
  });
});
