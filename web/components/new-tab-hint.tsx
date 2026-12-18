/** Kündigt Screenreadern an, dass ein Link einen neuen Tab öffnet (WCAG G201). */
export function NewTabHint() {
  return <span className="sr-only"> (öffnet in neuem Tab)</span>
}
