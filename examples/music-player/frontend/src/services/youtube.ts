import type { DispatchInput, HestiaResponse } from "@asaidimu/hestia";
import { getClient } from "./hestia";

/**
 * The YouTube importer is a Hestia module. Its messages are not in the
 * generated route table, so they are dispatched by name through the shared
 * client — the same path every built-in feature uses.
 */
const CREATE = "youtube:import:job:create";
const GET = "youtube:import:job:get";
const LIST = "youtube:import:job:list";
const CANCEL = "youtube:import:job:cancel";

export type ImportStatus =
  | "queued"
  | "preparing"
  | "extracting"
  | "downloading"
  | "importing"
  | "done"
  | "error"
  | "cancelled"
  | (string & {});

const STATUS_LABELS: Record<string, string> = {
  queued: "Queued",
  preparing: "Preparing downloader",
  extracting: "Reading playlist",
  downloading: "Downloading tracks",
  importing: "Adding to library",
  done: "Imported",
  error: "Import failed",
  cancelled: "Cancelled",
};

export function importStatusLabel(status: ImportStatus | undefined): string {
  if (!status) return "Importing";
  return STATUS_LABELS[status] ?? status;
}

export function isTerminalStatus(status: ImportStatus | undefined): boolean {
  return status === "done" || status === "error" || status === "cancelled";
}

/** Job progress is reported as 0–100; the ProgressBar component wants 0–1. */
export function progressFraction(progress: number): number {
  if (!Number.isFinite(progress)) return 0;
  return Math.min(1, Math.max(0, progress / 100));
}

/** Wire shape of an import job (matches the Go JobView). */
export interface YouTubeJob {
  id: string;
  url: string;
  status: ImportStatus;
  progress: number;
  message: string;
  albumId?: string;
  error?: string;
  created: number;
}

interface DocumentEnvelope<T> {
  data: T;
}

type CustomDispatch = (
  name: string,
  input?: DispatchInput,
) => Promise<HestiaResponse<unknown>>;

async function call<T>(name: string, input?: DispatchInput): Promise<T> {
  // HestiaClient exposes the transport as `.client`; `dispatch` there is typed
  // against the generated RouteName union, so a module message name is passed
  // through with an explicit cast.
  const { client } = getClient() as unknown as { client: { dispatch: CustomDispatch } };
  const response = await client.dispatch(name, input);
  return response.data as T;
}

/** Start an import and return the queued job. */
export async function startImport(url: string): Promise<YouTubeJob> {
  const envelope = await call<DocumentEnvelope<YouTubeJob>>(CREATE, {
    payload: { url },
  });
  return envelope.data;
}

/** Read the current state of a job. */
export async function getJob(jobId: string): Promise<YouTubeJob> {
  const envelope = await call<DocumentEnvelope<YouTubeJob>>(GET, {
    arguments: { job_id: jobId },
  });
  return envelope.data;
}

/** List recent imports, newest first. */
export async function listJobs(): Promise<YouTubeJob[]> {
  const envelope = await call<DocumentEnvelope<YouTubeJob[]>>(LIST);
  return envelope.data ?? [];
}

/** Cancel a running import. */
export async function cancelJob(jobId: string): Promise<YouTubeJob> {
  const envelope = await call<DocumentEnvelope<YouTubeJob>>(CANCEL, {
    arguments: { job_id: jobId },
  });
  return envelope.data;
}
