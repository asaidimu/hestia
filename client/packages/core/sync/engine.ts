import { stripEnvelope } from "./local-store";
import type {
  ConflictStrategy,
  OutboxOp,
  SyncDocument,
  SyncEngineOptions,
  SyncLocalStore,
  SyncRemoteTransport,
  SyncStatus,
} from "./types";

function isConflictError(e: any): boolean {
  const code = e?.code ?? e?.data?.code;
  return code === "CONFLICT" || code === "ERR_CONFLICT" || e?.status === 409;
}
function isOfflineError(e: any): boolean {
  const code = e?.code ?? e?.data?.code;
  return code === "REMOTE_OFFLINE" || code === "NETWORK_ERROR" || e?.name === "TypeError";
}

export class SyncEngine {
  private status: SyncStatus = { online: true, pushing: false, pulling: false, pendingOps: 0 };
  private strategy: ConflictStrategy;
  private onConflict?: SyncEngineOptions["onConflict"];
  private timer: ReturnType<typeof setInterval> | null = null;
  private collections: string[] = [];

  constructor(
    private local: SyncLocalStore,
    private remote: SyncRemoteTransport,
    opts: SyncEngineOptions = {},
  ) {
    this.strategy = opts.conflictStrategy ?? "server-wins";
    this.onConflict = opts.onConflict;
  }

  track(...collections: string[]) {
    for (const c of collections) if (!this.collections.includes(c)) this.collections.push(c);
  }

  getStatus(): SyncStatus {
    return { ...this.status, online: this.remote.online, pendingOps: this.local.pendingCount() };
  }

  async refreshStatus(): Promise<SyncStatus> {
    const anyLocal: any = this.local as any;
    if (typeof anyLocal.refreshPendingCount === 'function') {
      this.status.pendingOps = await anyLocal.refreshPendingCount();
    } else {
      this.status.pendingOps = this.local.pendingCount();
    }
    return this.getStatus();
  }

  async create(collection: string, data: Record<string, unknown>): Promise<SyncDocument> {
    const id = crypto.randomUUID().replace(/-/g, "");
    const now = new Date().toISOString();
    const doc: SyncDocument = {
      ...data,
      _id_: id,
      _metadata_: { checksum: "local", created: now, updated: now, version: 1 },
    };
    await this.local.putLocal(collection, doc);
    await this.local.enqueue({ op: "create", collection, docId: id, data: stripEnvelope(doc), baseVersion: 0 });
    await this.refreshStatus();
    return doc;
  }

  async update(collection: string, id: string, patch: Record<string, unknown>): Promise<SyncDocument> {
    const cur = await this.local.getLocal(collection, id);
    if (!cur) throw new Error(`Local document not found: ${collection}/${id}`);
    const now = new Date().toISOString();
    const next: SyncDocument = {
      ...cur,
      ...patch,
      _id_: id,
      _metadata_: { ...cur._metadata_, updated: now, version: (cur._metadata_.version ?? 0) + 1, checksum: "local" },
    };
    await this.local.putLocal(collection, next);
    await this.local.enqueue({ op: "update", collection, docId: id, data: stripEnvelope(next), baseVersion: cur._metadata_.version ?? 0 });
    await this.refreshStatus();
    return next;
  }

  async delete(collection: string, id: string): Promise<void> {
    const cur = await this.local.getLocal(collection, id);
    const baseVersion = cur?._metadata_.version ?? 0;
    await this.local.deleteLocal(collection, id);
    await this.local.enqueue({ op: "delete", collection, docId: id, data: null, baseVersion });
    await this.refreshStatus();
  }

  async syncOnce(): Promise<SyncStatus> {
    if (!this.remote.online) {
      this.status.lastError = "offline";
      return this.getStatus();
    }
    try {
      await this.push();
      await this.pull();
      this.status.lastError = undefined;
    } catch (e: any) {
      this.status.lastError = e?.message ?? String(e);
    }
    await this.refreshStatus();
    return this.getStatus();
  }

  startAutoSync(intervalMs = 2000) {
    this.stopAutoSync();
    this.timer = setInterval(() => { void this.syncOnce(); }, intervalMs);
  }
  stopAutoSync() {
    if (this.timer) clearInterval(this.timer);
    this.timer = null;
  }

  async push(): Promise<void> {
    if (this.status.pushing) return;
    this.status.pushing = true;
    try {
      const ops = await this.local.peekOutbox(100);
      for (const op of ops) {
        try {
          await this.applyPush(op);
          await this.local.removeOutbox(op.id);
        } catch (e: any) {
          if (isConflictError(e)) {
            const remote = (e?.remote as SyncDocument | undefined) ?? (await this.remote.get(op.collection, op.docId).catch(() => null));
            const decision = await this.resolveConflict(op, remote);
            if (decision === "drop") {
              if (remote) await this.local.putLocal(op.collection, remote);
              await this.local.removeOutbox(op.id);
            } else if (decision === "keep-local") {
              await this.local.markOutboxError(op.id, "conflict:keep-local");
            } else {
              await this.local.markOutboxError(op.id, "conflict");
            }
          } else if (isOfflineError(e) || !this.remote.online) {
            break;
          } else {
            await this.local.markOutboxError(op.id, e?.message ?? String(e));
            if ((e?.code === "NOT_FOUND" || e?.code === "SYNC-001-NF") && op.op === "update") {
              await this.local.removeOutbox(op.id);
            }
          }
        }
      }
      this.status.lastPushAt = new Date().toISOString();
      await this.refreshStatus();
    } finally {
      this.status.pushing = false;
    }
  }

  private async applyPush(op: OutboxOp): Promise<void> {
    if (op.op === "create") {
      const created = await this.remote.create(op.collection, op.data ?? {}, op.docId);
      // Reconcile server-assigned IDs (Hestia assigns _id_). Move local doc + rewrite pending ops.
      if (created._id_ !== op.docId) {
        await this.local.deleteLocal(op.collection, op.docId);
        await this.local.putLocal(op.collection, created);
        const pending = await this.local.peekOutbox(1000);
        for (const p of pending) {
          if (p.id === op.id) continue;
          if (p.collection === op.collection && p.docId === op.docId) {
            // rewrite by marking old removed and re-enqueueing with new id
            await this.local.removeOutbox(p.id);
            await this.local.enqueue({ op: p.op, collection: p.collection, docId: created._id_, data: p.data, baseVersion: p.baseVersion });
          }
        }
      } else {
        await this.local.putLocal(op.collection, created);
      }
      return;
    }
    if (op.op === "update") {
      // Lightweight OCC: if we know baseVersion, confirm remote hasn't advanced.
      if (op.baseVersion > 0) {
        const current = await this.remote.get(op.collection, op.docId);
        if (current && (current._metadata_?.version ?? 0) !== op.baseVersion) {
          const err: any = new Error("CONFLICT");
          err.code = "CONFLICT";
          err.remote = current;
          throw err;
        }
      }
      const updated = await this.remote.update(op.collection, op.docId, op.data ?? {}, op.baseVersion);
      await this.local.putLocal(op.collection, updated);
      return;
    }
    if (op.op === "delete") {
      if (op.baseVersion > 0) {
        const current = await this.remote.get(op.collection, op.docId);
        if (current && (current._metadata_?.version ?? 0) !== op.baseVersion) {
          const err: any = new Error("CONFLICT");
          err.code = "CONFLICT";
          err.remote = current;
          throw err;
        }
      }
      await this.remote.delete(op.collection, op.docId, op.baseVersion);
      await this.local.deleteLocal(op.collection, op.docId);
    }
  }

  private async resolveConflict(op: OutboxOp, remote: SyncDocument | null): Promise<"retry" | "drop" | "keep-local"> {
    if (this.onConflict) {
      const local = await this.local.getLocal(op.collection, op.docId);
      return this.onConflict({ collection: op.collection, docId: op.docId, local, remote, op });
    }
    if (this.strategy === "server-wins") return "drop";
    if (this.strategy === "client-wins") return "keep-local";
    return "retry";
  }

  async pull(): Promise<void> {
    if (this.status.pulling) return;
    this.status.pulling = true;
    try {
      for (const collection of this.collections) {
        let cursor = await this.local.getCursor(collection);
        for (;;) {
          const batch = await this.remote.pull(collection, cursor.updatedAfter, cursor.lastDocId, 50);
          if (batch.length === 0) break;
          for (const remoteDoc of batch) {
            await this.mergePulled(collection, remoteDoc);
            cursor = { collection, updatedAfter: remoteDoc._metadata_.updated, lastDocId: remoteDoc._id_ };
          }
          await this.local.setCursor(cursor);
          if (batch.length < 50) break;
        }
      }
      this.status.lastPullAt = new Date().toISOString();
      await this.refreshStatus();
    } finally {
      this.status.pulling = false;
    }
  }

  private async mergePulled(collection: string, remoteDoc: SyncDocument) {
    const pending = (await this.local.peekOutbox(1000)).some((o) => o.collection === collection && o.docId === remoteDoc._id_);
    if (pending) return;
    const local = await this.local.getLocal(collection, remoteDoc._id_);
    if (!local) { await this.local.putLocal(collection, remoteDoc); return; }
    if ((remoteDoc._metadata_?.version ?? 0) >= (local._metadata_?.version ?? 0)) {
      await this.local.putLocal(collection, remoteDoc);
    }
  }
}
