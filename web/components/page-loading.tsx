import { Skeleton } from "@/components/ui/skeleton"

/**
 * Platzhalter, während eine Seite lädt: Kopfzeile, Werkzeugleiste und Liste in
 * der Form der meisten Seiten. Erscheint leicht verzögert, damit schnelle
 * Wechsel nicht flackern.
 */
export function PageLoading() {
  return (
    <div
      role="status"
      aria-live="polite"
      className="flex animate-in flex-col gap-6 delay-200 duration-300 fill-mode-both fade-in"
    >
      <span className="sr-only">Seite wird geladen …</span>
      <div aria-hidden className="flex flex-col gap-2 pb-2">
        <Skeleton className="h-8 w-56 max-w-full" />
        <Skeleton className="h-4 w-80 max-w-full" />
      </div>
      <div aria-hidden className="flex items-center gap-2">
        <Skeleton className="h-9 w-64 max-w-full" />
        <Skeleton className="ml-auto h-9 w-28" />
      </div>
      <div aria-hidden className="overflow-hidden rounded-xl border bg-card">
        {Array.from({ length: 6 }, (_, i) => (
          <div
            key={i}
            className="flex items-center gap-4 border-b px-4 py-3.5 last:border-b-0"
          >
            <Skeleton className="size-8 shrink-0 rounded-full" />
            <Skeleton
              className="h-4"
              style={{ width: `${[42, 30, 54, 36, 48, 28][i]}%` }}
            />
            <Skeleton className="ml-auto h-4 w-16 max-sm:hidden" />
          </div>
        ))}
      </div>
    </div>
  )
}
