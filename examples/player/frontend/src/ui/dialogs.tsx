import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";
import { Modal } from "./Modal";

interface PromptOptions {
  title: string;
  label: string;
  initial?: string;
  confirmLabel?: string;
}

interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
}

interface Dialogs {
  /** Ask for one line of text. Resolves `null` if dismissed. */
  prompt(options: PromptOptions): Promise<string | null>;
  confirm(options: ConfirmOptions): Promise<boolean>;
}

type ActiveDialog =
  | { type: "prompt"; options: PromptOptions; resolve: (value: string | null) => void }
  | { type: "confirm"; options: ConfirmOptions; resolve: (value: boolean) => void };

const DialogContext = createContext<Dialogs | null>(null);

export function DialogProvider({ children }: { children: ReactNode }) {
  const [active, setActive] = useState<ActiveDialog | null>(null);
  const [text, setText] = useState("");

  const prompt = useCallback(
    (options: PromptOptions) =>
      new Promise<string | null>((resolve) => {
        setText(options.initial ?? "");
        setActive({ type: "prompt", options, resolve });
      }),
    [],
  );

  const confirm = useCallback(
    (options: ConfirmOptions) =>
      new Promise<boolean>((resolve) => {
        setActive({ type: "confirm", options, resolve });
      }),
    [],
  );

  const api = useMemo<Dialogs>(() => ({ prompt, confirm }), [prompt, confirm]);

  function close(result: string | boolean | null) {
    if (!active) return;
    if (active.type === "prompt") active.resolve(typeof result === "string" ? result : null);
    else active.resolve(result === true);
    setActive(null);
  }

  return (
    <DialogContext.Provider value={api}>
      {children}
      {active?.type === "prompt" && (
        <Modal title={active.options.title} onClose={() => close(null)}>
          <form
            className="stack"
            onSubmit={(event) => {
              event.preventDefault();
              const trimmed = text.trim();
              if (trimmed) close(trimmed);
            }}
          >
            <label className="field">
              <span className="field-label">{active.options.label}</span>
              <input
                value={text}
                onChange={(event) => setText(event.target.value)}
                autoFocus
                maxLength={120}
              />
            </label>
            <div className="modal-actions">
              <button type="button" className="btn btn-ghost" onClick={() => close(null)}>
                Cancel
              </button>
              <button type="submit" className="btn btn-primary" disabled={!text.trim()}>
                {active.options.confirmLabel ?? "Save"}
              </button>
            </div>
          </form>
        </Modal>
      )}
      {active?.type === "confirm" && (
        <Modal title={active.options.title} onClose={() => close(false)}>
          <div className="stack">
            <p>{active.options.message}</p>
            <div className="modal-actions">
              <button className="btn btn-ghost" onClick={() => close(false)} autoFocus>
                Cancel
              </button>
              <button
                className={active.options.danger ? "btn btn-danger" : "btn btn-primary"}
                onClick={() => close(true)}
              >
                {active.options.confirmLabel ?? "Confirm"}
              </button>
            </div>
          </div>
        </Modal>
      )}
    </DialogContext.Provider>
  );
}

export function useDialogs(): Dialogs {
  const dialogs = useContext(DialogContext);
  if (!dialogs) throw new Error("useDialogs must be used inside DialogProvider");
  return dialogs;
}
