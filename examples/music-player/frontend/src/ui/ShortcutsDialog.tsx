import { SHORTCUTS } from "./useShortcuts";
import { Modal } from "./Modal";

export function ShortcutsDialog({ onClose }: { onClose: () => void }) {
  return (
    <Modal title="Keyboard shortcuts" onClose={onClose}>
      <dl className="shortcuts">
        {SHORTCUTS.map(({ keys, action }) => (
          <div key={keys} className="shortcut">
            <dt>
              {keys.split(" ").map((part, index) =>
                part === "+" ? (
                  <span key={index} className="shortcut-plus">
                    +
                  </span>
                ) : (
                  <kbd key={index}>{part}</kbd>
                ),
              )}
            </dt>
            <dd>{action}</dd>
          </div>
        ))}
      </dl>
    </Modal>
  );
}
