/** Shared Anansi / Hestia document envelope (go-anansi DocumentModel compatible). */
export type SyncDocumentMetadata = {
  checksum: string;
  created: string;
  updated: string;
  version: number;
  signature?: string;
};

export type SyncDocument<T extends Record<string, unknown> = Record<string, unknown>> = T & {
  _id_: string;
  _metadata_: SyncDocumentMetadata;
};

export type OutboxOp = {
  id: string;
  op: "create" | "update" | "delete";
  collection: string;
  docId: string;
  data: Record<string, unknown> | null;
  baseVersion: number;
  createdAt: string;
  attempts: number;
  lastError?: string;
};

export type SyncCursor = {
  collection: string;
  updatedAfter: string;
  lastDocId: string;
};

export type SyncStatus = {
  online: boolean;
  pushing: boolean;
  pulling: boolean;
  lastPushAt?: string;
  lastPullAt?: string;
  pendingOps: number;
  lastError?: string;
};

export type ConflictStrategy = "server-wins" | "client-wins" | "manual";

export type SyncEngineOptions = {
  conflictStrategy?: ConflictStrategy;
  onConflict?: (info: {
    collection: string;
    docId: string;
    local: SyncDocument | null;
    remote: SyncDocument | null;
    op: OutboxOp;
  }) => Promise<"retry" | "drop" | "keep-local">;
};

/** Transport interface used by the sync engine. */
export interface SyncRemoteTransport {
  online: boolean;
  get(collection: string, id: string): Promise<SyncDocument | null>;
  create(
    collection: string,
    data: Record<string, unknown>,
    preferredId?: string,
  ): Promise<SyncDocument>;
  update(
    collection: string,
    id: string,
    patch: Record<string, unknown>,
    expectedVersion: number,
  ): Promise<SyncDocument>;
  delete(collection: string, id: string, expectedVersion: number): Promise<boolean>;
  pull(
    collection: string,
    updatedAfter: string,
    lastDocId: string,
    limit?: number,
  ): Promise<SyncDocument[]>;
}

export interface SyncLocalStore {
  putLocal(collection: string, doc: SyncDocument): Promise<void>;
  getLocal(collection: string, id: string): Promise<SyncDocument | null>;
  listLocal(collection: string): Promise<SyncDocument[]>;
  deleteLocal(collection: string, id: string): Promise<void>;
  enqueue(op: Omit<OutboxOp, "id" | "createdAt" | "attempts">): Promise<OutboxOp>;
  peekOutbox(limit?: number): Promise<OutboxOp[]>;
  removeOutbox(id: string): Promise<void>;
  markOutboxError(id: string, err: string): Promise<void>;
  pendingCount(): number;
  getCursor(collection: string): Promise<SyncCursor>;
  setCursor(cursor: SyncCursor): Promise<void>;
  isTombstoned(collection: string, id: string): boolean;
  clearAll(): Promise<void>;
  flush?(): Promise<void>;
}
