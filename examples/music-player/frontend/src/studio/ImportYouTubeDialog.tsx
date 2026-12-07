import { useState } from "react";
import { Ban, CheckCircle2, XCircle } from "lucide-react";
import { Field } from "../ui/Field";
import { Modal } from "../ui/Modal";
import { ProgressBar } from "../ui/ProgressBar";
import { useYouTubeImports } from "../state/youtube-imports";
import {
  importStatusLabel,
  isTerminalStatus,
  progressFraction,
  type YouTubeJob,
} from "../services/youtube";

function StatusIcon({ job }: { job: YouTubeJob }) {
  if (job.status === "error") return <XCircle size={18} />;
  if (job.status === "done") return <CheckCircle2 size={18} />;
  if (job.status === "cancelled") return <Ban size={18} />;
  return <span className="spinner spinner-sm" aria-hidden="true" />;
}

function ImportCard({ job }: { job: YouTubeJob }) {
  const percent = Math.round(progressFraction(job.progress) * 100);
  const tone =
    job.status === "error" ? " import-card-error" : job.status === "done" ? " import-card-done" : "";

  return (
    <section className={`import-card${tone}`} aria-live="polite">
      <div className="import-card-head">
        <span className="import-card-status">
          <StatusIcon job={job} />
          {importStatusLabel(job.status)}
        </span>
        <span className="dim">{percent}%</span>
      </div>
      <ProgressBar value={progressFraction(job.progress)} label={`Import ${percent}% complete`} />
      <p className="import-card-message">{job.message || "Working…"}</p>
      <p className="dim import-card-url" title={job.url}>
        {job.url}
      </p>
      {job.error && <p className="error">{job.error}</p>}
    </section>
  );
}

function HistoryRow({ job }: { job: YouTubeJob }) {
  return (
    <li className="import-row">
      <span className={`import-row-icon import-row-icon-${job.status}`}>
        <StatusIcon job={job} />
      </span>
      <div className="import-row-main">
        <span className="import-row-title">{job.message || importStatusLabel(job.status)}</span>
        <span className="dim import-row-url" title={job.url}>
          {job.url}
        </span>
      </div>
      <span className="import-row-badge">{importStatusLabel(job.status)}</span>
    </li>
  );
}

/**
 * Start a YouTube import and follow its progress. Closing this dialog does not
 * cancel the job: the Studio header keeps showing progress and the finished
 * album still appears in the library.
 */
export function ImportYouTubeDialog({ onClose }: { onClose: () => void }) {
  const { jobs, active, starting, error: importError, start, cancel, clearError } = useYouTubeImports();
  const [url, setUrl] = useState("");
  const [formError, setFormError] = useState<string | null>(null);

  const error = formError ?? importError;
  const history = jobs.filter((job) => job.id !== active?.id);

  async function submit() {
    const trimmed = url.trim();
    if (!trimmed) {
      setFormError("Paste a YouTube playlist or video URL");
      return;
    }
    setFormError(null);
    if (await start(trimmed)) setUrl("");
  }

  function changeUrl(next: string) {
    setUrl(next);
    setFormError(null);
    clearError();
  }

  return (
    <Modal
      title="Import from YouTube"
      wide
      onClose={onClose}
      footer={
        <div className="modal-actions">
          <button className="btn btn-ghost" onClick={onClose}>
            {active ? "Run in background" : "Close"}
          </button>
          {active ? (
            <button className="btn btn-danger" onClick={() => void cancel()}>
              Cancel import
            </button>
          ) : (
            <button
              className="btn btn-primary"
              onClick={() => void submit()}
              disabled={starting || !url.trim()}
            >
              {starting ? "Starting…" : "Start import"}
            </button>
          )}
        </div>
      }
    >
      <div className="stack">
        {active ? (
          <>
            <ImportCard job={active} />
            <p className="dim import-footnote">
              You can close this window — the import keeps running, and progress stays in the
              Studio header until it finishes.
            </p>
          </>
        ) : (
          <>
            <p className="dim">
              Paste a playlist or single video. Tracks download as MP3 and are added to a new
              album. Closing this window keeps the import running in the background.
            </p>
            <Field
              label="YouTube URL"
              hint="Playlists import every video; a single link imports one track."
            >
              <input
                className="input"
                placeholder="https://www.youtube.com/playlist?list=…"
                value={url}
                onChange={(event) => changeUrl(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter" && !starting && url.trim()) void submit();
                }}
                disabled={starting}
                autoFocus
              />
            </Field>
          </>
        )}

        {error && <div className="error-banner">{error}</div>}

        {history.length > 0 && (
          <section className="stack-sm">
            <h3 className="import-history-title">Recent imports</h3>
            <ul className="import-list">
              {history.slice(0, 6).map((job) => (
                <HistoryRow key={job.id} job={job} />
              ))}
            </ul>
          </section>
        )}

        {!active && isTerminalStatus(jobs[0]?.status) && (
          <p className="dim import-footnote">
            Finished imports stay in this list; close the window whenever you like.
          </p>
        )}
      </div>
    </Modal>
  );
}
