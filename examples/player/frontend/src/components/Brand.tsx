/** The Hestia mark: a hearth ring whose flame takes the colour of what is playing. */
export function Brand() {
  return (
    <span className="brand">
      <svg viewBox="0 0 24 24" width="26" height="26" aria-hidden="true">
        <circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" strokeWidth="1.6" />
        <circle className="brand-flame" cx="12" cy="12" r="3.6" />
      </svg>
      <span className="brand-word">Hestia</span>
    </span>
  );
}
