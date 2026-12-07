import type { Document, HestiaCollection } from "@asaidimu/hestia";

/** A stored document with its envelope id also available as plain `id`. */
export type Item<T extends Record<string, any>> = Document<T> & { id: string };

type Query<T extends Record<string, any>> = NonNullable<
  Parameters<HestiaCollection<T>["find"]>[0]
>;

/** Filter expression accepted by `collection.find`. */
export type Filter<T extends Record<string, any>> = NonNullable<Query<T>["filters"]>;

export function toItem<T extends Record<string, any>>(doc: Document<T>): Item<T> {
  return { ...doc, id: doc._id_ };
}

const PAGE_SIZE = 200;
const MAX_PAGES = 50;

/** Read every document of a collection, page by page. */
export async function fetchAll<T extends Record<string, any>>(
  store: HestiaCollection<T>,
  filters?: Filter<T>,
): Promise<Item<T>[]> {
  const items: Item<T>[] = [];
  for (let pageIndex = 0; pageIndex < MAX_PAGES; pageIndex++) {
    const query: Query<T> = {
      pagination: { type: "offset", offset: pageIndex * PAGE_SIZE, limit: PAGE_SIZE },
      ...(filters ? { filters } : {}),
    };
    const page = await store.find(query);
    for (const doc of page.data) items.push(toItem(doc));
    if (page.data.length < PAGE_SIZE) break;
  }
  return items;
}

/** Newest first, by creation time recorded in the envelope. */
export function newestFirst<T extends Record<string, any>>(items: Item<T>[]): Item<T>[] {
  const created = (item: Item<T>): number => {
    const value = (item._metadata_ as { created?: string | number } | undefined)?.created;
    const time = typeof value === "number" ? value : value ? Date.parse(value) : 0;
    return Number.isFinite(time) ? time : 0;
  };
  return [...items].sort((a, b) => created(b) - created(a));
}

export function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
