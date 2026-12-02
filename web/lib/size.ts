/** Dateigröße in KB oder MB. */
export function formatSize(bytes: number) {
  const mb = bytes / 1024 / 1024
  return mb >= 1
    ? `${mb.toLocaleString("de-DE", { maximumFractionDigits: 1 })} MB`
    : `${Math.max(1, Math.round(bytes / 1024))} KB`
}
