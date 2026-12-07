export interface BatchResult<T> {
  succeeded: T[];
  failed: Array<{ item: T; error: unknown }>;
}

interface BatchOptions {
  /** Requests in flight at once. Kept modest so a big batch does not flood the server. */
  concurrency?: number;
  /** Called after every item finishes, successfully or not. */
  onProgress?: (done: number, total: number) => void;
}

/**
 * Run `worker` over every item with limited concurrency. One item failing
 * never stops the rest; failures are collected so the caller can say exactly
 * what did and did not happen.
 */
export async function runBatch<T>(
  items: readonly T[],
  worker: (item: T) => Promise<void>,
  { concurrency = 4, onProgress }: BatchOptions = {},
): Promise<BatchResult<T>> {
  const result: BatchResult<T> = { succeeded: [], failed: [] };
  let next = 0;
  let done = 0;

  async function lane(): Promise<void> {
    while (next < items.length) {
      const item = items[next++];
      try {
        await worker(item);
        result.succeeded.push(item);
      } catch (error) {
        result.failed.push({ item, error });
      }
      done++;
      onProgress?.(done, items.length);
    }
  }

  await Promise.all(Array.from({ length: Math.min(concurrency, items.length) }, lane));
  return result;
}

/** "Liked 12 songs" or "Liked 10 of 12 songs; 2 failed". */
export function summarizeBatch(
  result: BatchResult<unknown>,
  verb: string,
  noun: string,
  nounPlural = `${noun}s`,
): string {
  const total = result.succeeded.length + result.failed.length;
  const name = (count: number) => (count === 1 ? noun : nounPlural);
  if (result.failed.length === 0) return `${verb} ${total} ${name(total)}`;
  return `${verb} ${result.succeeded.length} of ${total} ${nounPlural}; ${result.failed.length} failed`;
}
