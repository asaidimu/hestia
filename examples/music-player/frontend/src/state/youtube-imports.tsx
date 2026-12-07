import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { messageOf } from "../lib/entity";
import {
  cancelJob,
  getJob,
  isTerminalStatus,
  listJobs,
  startImport,
  type YouTubeJob,
} from "../services/youtube";
import { useToast } from "../ui/toast";
import { useCatalog } from "./catalog";

interface YouTubeImportsValue {
  /** Every job the module knows about, newest first. */
  jobs: YouTubeJob[];
  /** The running job, or null when nothing is importing. */
  active: YouTubeJob | null;
  /** True while the create request is in flight (including tool warm-up). */
  starting: boolean;
  error: string | null;
  start(url: string): Promise<boolean>;
  cancel(): Promise<void>;
  clearError(): void;
}

const YouTubeImportsContext = createContext<YouTubeImportsValue | null>(null);

function upsert(jobs: YouTubeJob[], job: YouTubeJob): YouTubeJob[] {
  const next = jobs.some((current) => current.id === job.id)
    ? jobs.map((current) => (current.id === job.id ? job : current))
    : [job, ...jobs];
  return [...next].sort((a, b) => b.created - a.created);
}

/**
 * Owns YouTube import jobs above the router so progress survives closing the
 * dialog (and leaving Studio). The dialog only renders this state; polling and
 * completion notifications never depend on it being mounted.
 */
export function YouTubeImportsProvider({ children }: { children: ReactNode }) {
  const { reload } = useCatalog();
  const { notify } = useToast();
  const [jobs, setJobs] = useState<YouTubeJob[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Reconnect to jobs already known by the module, including one that was
  // still running when the dialog was dismissed or Studio unmounted.
  useEffect(() => {
    let cancelled = false;
    void listJobs()
      .then((loaded) => {
        if (cancelled) return;
        setJobs((current) => {
          let merged = current;
          for (const job of loaded) merged = upsert(merged, job);
          return merged;
        });
        const running = loaded.find((job) => !isTerminalStatus(job.status));
        if (running) setActiveId(running.id);
      })
      .catch(() => {
        // History is a convenience; never block a new import on it.
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // Poll independently of the dialog. Closing the dialog keeps the job alive;
  // the Studio header shows its progress and completion still reloads the
  // library.
  useEffect(() => {
    if (!activeId) return;

    let stopped = false;
    let inFlight = false;

    const tick = async () => {
      if (inFlight) return;
      inFlight = true;
      try {
        const job = await getJob(activeId);
        if (stopped) return;
        setJobs((current) => upsert(current, job));
        if (!isTerminalStatus(job.status)) return;

        setActiveId(null);
        if (job.status === "done") {
          notify(job.message || "Import complete");
          void reload();
        } else if (job.status === "error") {
          notify(job.error || job.message || "Import failed");
        } else {
          notify("Import cancelled");
        }
      } catch {
        // Transient dispatch errors while polling are not fatal.
      } finally {
        inFlight = false;
      }
    };

    void tick();
    const timer = window.setInterval(() => void tick(), 700);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [activeId, notify, reload]);

  const start = useCallback(
    async (url: string) => {
      if (activeId) {
        setError("An import is already running. Close this dialog to let it finish.");
        return false;
      }
      setStarting(true);
      setError(null);
      try {
        const job = await startImport(url);
        setJobs((current) => upsert(current, job));
        setActiveId(job.id);
        return true;
      } catch (e) {
        setError(messageOf(e));
        return false;
      } finally {
        setStarting(false);
      }
    },
    [activeId],
  );

  const cancel = useCallback(async () => {
    if (!activeId) return;
    try {
      const job = await cancelJob(activeId);
      setJobs((current) => upsert(current, job));
      setActiveId(null);
      notify("Import cancelled");
    } catch (e) {
      setError(messageOf(e));
    }
  }, [activeId, notify]);

  const clearError = useCallback(() => setError(null), []);

  const value = useMemo<YouTubeImportsValue>(() => {
    const active = activeId ? jobs.find((job) => job.id === activeId) ?? null : null;
    return { jobs, active, starting, error, start, cancel, clearError };
  }, [jobs, activeId, starting, error, start, cancel, clearError]);

  return (
    <YouTubeImportsContext.Provider value={value}>{children}</YouTubeImportsContext.Provider>
  );
}

export function useYouTubeImports(): YouTubeImportsValue {
  const imports = useContext(YouTubeImportsContext);
  if (!imports) throw new Error("useYouTubeImports must be used inside YouTubeImportsProvider");
  return imports;
}
