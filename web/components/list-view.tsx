/**
 * Einheitlicher Aufbau jeder Liste: Suche und Filter, Tabelle, Seitennavigation.
 * Alle Seiten mit Tabellen gruppieren diese Teile hierüber, damit Abstände gleich bleiben.
 */
export function ListView({
  label,
  children,
}: {
  label?: string
  children: React.ReactNode
}) {
  return (
    <section aria-label={label} className="flex flex-col gap-3">
      {children}
    </section>
  )
}
