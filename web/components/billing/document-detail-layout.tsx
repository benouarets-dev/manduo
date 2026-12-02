export function DocumentDetailLayout({
  children,
  preview,
}: {
  children: React.ReactNode
  preview: React.ReactNode
}) {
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
