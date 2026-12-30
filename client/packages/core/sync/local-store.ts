import type { OutboxOp, SyncCursor, SyncDocument, SyncLocalStore } from "./types";

function key(collection: string, id: string) {
  return `${collection}::${id}`;
}

/** @asaidimu/query condition helpers (utils-database collections use QDSL filters). */
function eq(field: string, value: unknown) {
  return { field, operator: "eq", value };
}

function and(...conditions: Array<ReturnType<typeof eq>>) {
  return { operator: "and", conditions };
}

export function stripEnvelope(doc: SyncDocument): Record<string, unknown> {
  const { _id_, _metadata_, ...rest } = doc as any;
  return rest;
}

function clone<T>(v: T): T {
  if (typeof structuredClone === "function") return structuredClone(v);
  return JSON.parse(JSON.stringify(v));
}

type DocRow = { $id: string; collection: string; docId: string; doc: SyncDocument };
type OutboxRow = OutboxOp & { $id: string };
type CursorRow = SyncCursor & { $id: string };
type TombRow = { $id: string; collection: string; docId: string };

/**
 * Minimal Database shape compatible with @asaidimu/utils-database.
 * (ensureCollection accepts an Anansi SchemaDefinition-like object.)
 */
export interface SyncDatabaseLike {
  ensureCollection(schema: any): Promise<void>;
  collection<T = any>(name: string): Promise<{
    create(initial: any): Promise<{ $id?: string; state(): any; update(p: any): Promise<boolean>; delete(): Promise<boolean> }>;
    find(query: any): Promise<any | null>;
    filter(query: any): Promise<any[]>;
    list(opts: any): Promise<AsyncIterator<any[]>>;
    update(query: any, data: any): Promise<number>;
    delete(query: any): Promise<number>;
  }>;
}

const DOCS = "__sync_docs__";
const OUTBOX = "__sync_outbox__";
const CURSORS = "__sync_cursors__";
const TOMBS = "__sync_tombs__";

const schemas = [
  {
    name: DOCS,
    version: "1.0.0",
    fields: {
      collection: { name: "collection", type: "string", required: true },
      docId: { name: "docId", type: "string", required: true },
      doc: { name: "doc", type: "record", required: true },
    },
    indexes: [
      { name: "by_collection", fields: ["collection"], type: "normal" },
      { name: "by_collection_doc", fields: ["collection", "docId"], type: "normal" },
    ],
  },
  {
    name: OUTBOX,
    version: "1.0.0",
    fields: {
      id: { name: "id", type: "string", required: true, unique: true },
      op: { name: "op", type: "string", required: true },
      collection: { name: "collection", type: "string", required: true },
      docId: { name: "docId", type: "string", required: true },
      data: { name: "data", type: "record", required: true },
      baseVersion: { name: "baseVersion", type: "number", required: true },
      createdAt: { name: "createdAt", type: "string", required: true },
      attempts: { name: "attempts", type: "number", required: true },
      lastError: { name: "lastError", type: "string", required: true, default: "" },
    },
    indexes: [
      { name: "by_id", fields: ["id"], type: "unique", unique: true },
      { name: "by_createdAt", fields: ["createdAt"], type: "normal" },
    ],
  },
  {
    name: CURSORS,
    version: "1.0.0",
    fields: {
      collection: { name: "collection", type: "string", required: true, unique: true },
      updatedAfter: { name: "updatedAfter", type: "string", required: true },
      lastDocId: { name: "lastDocId", type: "string", required: true },
    },
    indexes: [
      { name: "by_collection", fields: ["collection"], type: "unique", unique: true },
    ],
  },
  {
    name: TOMBS,
    version: "1.0.0",
    fields: {
      collection: { name: "collection", type: "string", required: true },
      docId: { name: "docId", type: "string", required: true },
    },
    indexes: [
      { name: "by_collection", fields: ["collection"], type: "normal" },
      { name: "by_collection_doc", fields: ["collection", "docId"], type: "normal" },
    ],
  },
] as any[];

/**
 * Granular local sync store backed by @asaidimu/utils-database (Anansi-compatible).
 * Uses per-record documents for docs/outbox/cursors/tombstones instead of whole-state snapshots.
 */
export class DatabaseSyncLocalStore implements SyncLocalStore {
  private constructor(private db: SyncDatabaseLike) {}

  static async open(db: SyncDatabaseLike): Promise<DatabaseSyncLocalStore> {
    for (const schema of schemas) await db.ensureCollection(schema);
    const store = new DatabaseSyncLocalStore(db);
    await store.refreshPendingCount();
    const tcol = await store.tombs();
    const rows = await store.allRows(tcol);
    for (const r of rows as any[]) {
      const st = r.state ? r.state() : r;
      if (st?.collection && st?.docId) (store as any)._tombs.add(`${st.collection}::${st.docId}`);
    }
    return store;
  }

  private async docs() { return this.db.collection<DocRow>(DOCS); }
  private async outbox() { return this.db.collection<OutboxRow>(OUTBOX); }
  private async cursors() { return this.db.collection<CursorRow>(CURSORS); }
  private async tombs() { return this.db.collection<TombRow>(TOMBS); }

  async putLocal(collection: string, doc: SyncDocument): Promise<void> {
    const col = await this.docs();
    const existing = await col.find(and(eq("collection", collection), eq("docId", doc._id_)) as any);
    if (existing) {
      await (existing as any).update({ doc: clone(doc), collection, docId: doc._id_ });
    } else {
      await col.create({ collection, docId: doc._id_, doc: clone(doc) });
    }
    // clear tombstone if any
    const tcol = await this.tombs();
    const tomb = await tcol.find(and(eq("collection", collection), eq("docId", doc._id_)) as any);
    if (tomb) await (tomb as any).delete();
    this._tombs.delete(key(collection, doc._id_));
  }

  async getLocal(collection: string, id: string): Promise<SyncDocument | null> {
    const col = await this.docs();
    const row = await col.find(and(eq("collection", collection), eq("docId", id)) as any);
    if (!row) return null;
    const state = (row as any).state ? (row as any).state() : row;
    return clone(state.doc ?? state.data?.doc ?? null);
  }

  async listLocal(collection: string): Promise<SyncDocument[]> {
    const col = await this.docs();
    const rows = (await this.allRows(col)).filter((r:any)=>{const st=r.state?r.state():r; return st.collection===collection;});
    return rows.map((r: any) => {
      const s = r.state ? r.state() : r;
      return clone(s.doc);
    }).filter(Boolean);
  }

  async deleteLocal(collection: string, id: string): Promise<void> {
    const col = await this.docs();
    const row = await col.find(and(eq("collection", collection), eq("docId", id)) as any);
    if (row) await (row as any).delete();
    const tcol = await this.tombs();
    const existing = await tcol.find(and(eq("collection", collection), eq("docId", id)) as any);
    if (!existing) await tcol.create({ collection, docId: id });
    this._tombs.add(key(collection, id));
  }

  async enqueue(op: Omit<OutboxOp, "id" | "createdAt" | "attempts">): Promise<OutboxOp> {
    const col = await this.outbox();
    const full: OutboxOp = { ...op, id: crypto.randomUUID(), createdAt: new Date().toISOString(), attempts: 0 };
    await col.create({ ...full, lastError: "" } as any);
    this._pendingCount++;
    return full;
  }

  async allRows(col: any): Promise<any[]> {
    // Try list() (async iterator of pages); fallback to filter({}).
    if (typeof col.list === 'function') {
      const it = await col.list({ type: "offset", offset: 0, limit: 1000 });
      const out: any[] = [];
      // AsyncIterator protocol
      while (true) {
        const n = await it.next();
        const page = n.value ?? [];
        for (const item of page) out.push(item);
        // utils-database marks the final page done=true while still carrying rows.
        if (n.done || page.length === 0) break;
      }
      return out;
    }
    if (typeof col.filter === 'function') return await col.filter({} as any);
    return [];
  }

  async peekOutbox(limit = 50): Promise<OutboxOp[]> {
    const col = await this.outbox();
    const rows = await this.allRows(col);
    const items = rows.map((r: any) => { const s = r.state ? r.state() : r; return clone(s) as OutboxOp; });
    items.sort((a, b) => a.createdAt.localeCompare(b.createdAt));
    return items.slice(0, limit);
  }

  async removeOutbox(id: string): Promise<void> {
    const col = await this.outbox();
    const row = await col.find(eq("id", id) as any);
    if (row) { await (row as any).delete(); this._pendingCount = Math.max(0, this._pendingCount - 1); }
  }

  async markOutboxError(id: string, err: string): Promise<void> {
    const col = await this.outbox();
    const row = await col.find(eq("id", id) as any);
    if (row) {
      const s = (row as any).state ? (row as any).state() : row;
      await (row as any).update({ attempts: (s.attempts ?? 0) + 1, lastError: err });
    }
  }

  pendingCount() {
    // synchronous count not available from async DB; return 0 and rely on peek/getStatus async paths.
    // SyncEngine.getStatus() calls this synchronously; we keep a cached value.
    return this._pendingCount;
  }
  private _pendingCount = 0;

  async refreshPendingCount(): Promise<number> {
    const col = await this.outbox();
    const rows = await this.allRows(col);
    this._pendingCount = rows.length;
    return this._pendingCount;
  }

  async getCursor(collection: string): Promise<SyncCursor> {
    const col = await this.cursors();
    const row = await col.find(eq("collection", collection) as any);
    if (!row) return { collection, updatedAfter: "", lastDocId: "" };
    const s = (row as any).state ? (row as any).state() : row;
    return { collection, updatedAfter: s.updatedAfter ?? "", lastDocId: s.lastDocId ?? "" };
  }

  async setCursor(cursor: SyncCursor): Promise<void> {
    const col = await this.cursors();
    const row = await col.find(eq("collection", cursor.collection) as any);
    if (row) await (row as any).update({ updatedAfter: cursor.updatedAfter, lastDocId: cursor.lastDocId });
    else await col.create({ ...cursor } as any);
  }

  isTombstoned(collection: string, id: string): boolean {
    // sync check not possible; engine uses async merge paths mainly. keep conservative false.
    return this._tombs.has(key(collection, id));
  }
  private _tombs = new Set<string>();

  async hasTombstone(collection: string, id: string): Promise<boolean> {
    const col = await this.tombs();
    const row = await col.find(and(eq("collection", collection), eq("docId", id)) as any);
    const v = !!row;
    if (v) this._tombs.add(key(collection, id)); else this._tombs.delete(key(collection, id));
    return v;
  }

  async clearAll(): Promise<void> {
    for (const name of [DOCS, OUTBOX, CURSORS, TOMBS]) {
      const col = await this.db.collection(name);
      const rows = await col.filter({} as any);
      for (const r of rows) await (r as any).delete();
    }
    this._pendingCount = 0;
    this._tombs.clear();
  }

  async flush(): Promise<void> { /* no-op, DB writes are immediate */ }
}
