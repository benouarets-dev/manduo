import { DetailSheet } from "@/components/detail-sheet"

/**
 * Detailseite eines Belegs. Ohne `panel`: Inhalt links, Vorschau rechts (Portal, externe Angebote).
 * Mit `panel` (Verwaltung, Jira-Stil): Beleg und Inhalt links, festes Detail-Panel rechts.
 */
export function DocumentDetailLayout({
  children,
  preview,
  panel,
}: {
  children: React.ReactNode
  preview: React.ReactNode
  panel?: React.ReactNode
}) {
  if (panel) {
    return (
      <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="flex min-w-0 flex-col gap-5">
          {preview}
          {children}
        </div>
        <DetailSheet breakpoint="lg">
          <aside
            aria-label="Belegdetails"
            className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-4"
          >
            {panel}
          </aside>
        </DetailSheet>
      </div>
    )
  }
  return (
    <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.12fr)]">
      <div className="flex min-w-0 flex-col gap-6">{children}</div>
      <aside
        aria-label="Dokumentvorschau"
        className="min-w-0 xl:sticky xl:top-16"
      >
        {preview}
      </aside>
    </div>
  )
}
