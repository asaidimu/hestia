import type { Transport } from "../core/client";
import type { SyncDocument, SyncRemoteTransport } from "./types";

interface SingleEnvelope<T extends Record<string, any>> { data: T }
interface QueryEnvelope<T extends Record<string, any>> { data: T[] }

function asSyncDoc<T extends Record<string, any>>(doc: any): SyncDocument<T> {
  return doc as SyncDocument<T>;
}

/**
 * RemoteTransport backed by real Hestia collection messages.
 *
 * Notes:
 * - Uses system:collections:document:* routes via Transport.dispatch.
 * - `pull` uses a QDSL query sorted by _metadata_.updated asc, _id_ asc and
 *   filters for updated > cursor.updatedAfter OR (updated == cursor.updatedAfter AND _id_ > cursor.lastDocId).
 * - Hestia's generic update/delete endpoints currently do not enforce expectedVersion;
 *   SyncEngine performs a best-effort read-compare before writes when baseVersion is known.
 */
export class HestiaCollectionRemote implements SyncRemoteTransport {
  online = true;

  constructor(private client: Transport) {}

  private requireOnline() {
    if (!this.online) {
      const err: any = new Error("REMOTE_OFFLINE");
      err.code = "REMOTE_OFFLINE";
      throw err;
    }
  }

  async get(collection: string, id: string): Promise<SyncDocument | null> {
    this.requireOnline();
    try {
      const res = await this.client.dispatch<SingleEnvelope<SyncDocument>>(
        "system:collections:document:get" as any,
        { arguments: { name: collection, doc_id: id } },
      );
      return res.data?.data ? asSyncDoc(res.data.data) : null;
    } catch (e: any) {
      if (e?.code === "SYNC-001-NF" || e?.code === "NOT_FOUND" || e?.code === "ERR_NOT_FOUND") return null;
      throw e;
    }
  }

  async create(collection: string, data: Record<string, unknown>, _preferredId?: string): Promise<SyncDocument> {
    this.requireOnline();
    // Hestia server assigns _id_/_metadata_; preferredId is not supported by generic API.
    // We strip envelope keys defensively.
    const { _id_, _metadata_, ...rest } = data as any;
    const res = await this.client.dispatch<SingleEnvelope<SyncDocument>>(
      "system:collections:document:create" as any,
      { arguments: { name: collection }, payload: rest },
    );
    return asSyncDoc(res.data.data);
  }

  async update(collection: string, id: string, patch: Record<string, unknown>, _expectedVersion: number): Promise<SyncDocument> {
    this.requireOnline();
    const { _id_, _metadata_, ...rest } = patch as any;
    const res = await this.client.dispatch<SingleEnvelope<SyncDocument>>(
      "system:collections:document:update" as any,
      { arguments: { name: collection, doc_id: id }, payload: rest },
    );
    return asSyncDoc(res.data.data);
  }

  async delete(collection: string, id: string, _expectedVersion: number): Promise<boolean> {
    this.requireOnline();
    await this.client.dispatch("system:collections:document:delete" as any, {
      arguments: { name: collection, doc_id: id },
    });
    return true;
  }

  async pull(collection: string, updatedAfter: string, lastDocId: string, limit = 100): Promise<SyncDocument[]> {
    this.requireOnline();
    // Watermark pull using metadata.updated + _id_ ordering.
    // If cursor is empty, fetch from beginning.
    // Go-anansi QDSL wire format:
    //   condition: { field, operator, value: <primitive> }
    //   group:     { operator: "and"|"or", conditions: [QueryFilter, ...] }
    // A group is used directly as `filters` (no extra "group" wrapper key).
    const cond = (field: string, operator: string, value: string) => ({
      condition: { field, operator, value },
    });
    let filters: any;
    if (updatedAfter) {
      filters = {
        operator: "or",
        conditions: [
          cond("_metadata_.updated", "gt", updatedAfter),
          {
            operator: "and",
            conditions: [
              cond("_metadata_.updated", "eq", updatedAfter),
              cond("_id_", "gt", lastDocId || ""),
            ],
          },
        ],
      };
    }

    const query: any = {
      sort: [
        { field: "_metadata_.updated", direction: "asc" },
        { field: "_id_", direction: "asc" },
      ],
      pagination: { type: "offset", offset: 0, limit },
    };
    if (filters) query.filters = filters;

    const res = await this.client.dispatch<QueryEnvelope<SyncDocument>>(
      "system:collections:document:query" as any,
      { arguments: { name: collection }, payload: query },
    );
    return (res.data?.data ?? []).map(asSyncDoc);
  }
}
