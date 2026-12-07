/** Three animated bars shown on the row that is playing. */
export function Equalizer({ active = true }: { active?: boolean }) {
  return (
    <span className={active ? "eq" : "eq eq-still"} aria-hidden="true">
      <i />
      <i />
      <i />
    </span>
  );
}
