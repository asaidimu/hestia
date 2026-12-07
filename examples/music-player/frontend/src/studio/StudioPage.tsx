import { useState } from "react";
import { PageSkeleton } from "../components/States";
import { messageOf } from "../lib/entity";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { provisionBackend } from "../services/hestia";
import { seedDemoCatalogue } from "../services/seed";
import { useToast } from "../ui/toast";
import { MusicStudio } from "./MusicStudio";
import { PodcastStudio } from "./PodcastStudio";

type Tab = "music" | "podcasts";

function BackendSetup() {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();
  const [busy, setBusy] = useState(false);

  async function run(label: string, work: () => Promise<string>) {
    setBusy(true);
    try {
      toast.notify(await work());
    } catch (e) {
      toast.notify(`${label} failed: ${messageOf(e)}`);
    } finally {
      setBusy(false);
    }
  }

  return (
    <details className="setup">
      <summary>Backend setup</summary>
      <div className="stack">
        <p className="dim">
          One-time tools for a new Hestia server. Both need an account that is allowed to manage
          collections and blob namespaces.
        </p>
        <div className="row-actions">
          <button
            className="btn btn-outline"
            disabled={busy}
            onClick={() =>
              void run("Provisioning", async () => {
                await provisionBackend(backend.api);
                await catalog.reload();
                return "Collections and blob namespaces are in place.";
              })
            }
          >
            Create collections
          </button>
          <button
            className="btn btn-outline"
            disabled={busy}
            onClick={() =>
              void run("Seeding", async () => {
                const seeded = await seedDemoCatalogue(backend);
                await catalog.reload();
                return seeded
                  ? "Demo catalogue created."
                  : "The catalogue already has artists, so nothing was seeded.";
              })
            }
          >
            Add demo content
          </button>
        </div>
      </div>
    </details>
  );
}

export function StudioPage() {
  const catalog = useCatalog();
  const [tab, setTab] = useState<Tab>("music");
  const [actionsSlot, setActionsSlot] = useState<HTMLDivElement | null>(null);

  if (catalog.loading) return <PageSkeleton />;

  return (
    <div className="page">
      <h1 className="page-greeting">Studio</h1>
      <div className="studio-head">
      <div className="tabs" role="tablist" aria-label="Studio sections">
        <button
          role="tab"
          aria-selected={tab === "music"}
          className={tab === "music" ? "tab tab-on" : "tab"}
          onClick={() => setTab("music")}
        >
          Music
        </button>
        <button
          role="tab"
          aria-selected={tab === "podcasts"}
          className={tab === "podcasts" ? "tab tab-on" : "tab"}
          onClick={() => setTab("podcasts")}
        >
          Podcasts
        </button>
      </div>
      <div className="studio-actions" ref={setActionsSlot} />
      </div>

      {tab === "music" ? (
        <MusicStudio actionsSlot={actionsSlot} />
      ) : (
        <PodcastStudio actionsSlot={actionsSlot} />
      )}

      <BackendSetup />
    </div>
  );
}
