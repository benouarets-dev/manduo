import { Skeleton } from "@/components/ui/skeleton"

/**
 * Platzhalter, während eine Seite lädt: Kopfzeile, Werkzeugleiste und Liste in
 * der Form der meisten Seiten. Erscheint leicht verzögert, damit schnelle
 * Wechsel nicht flackern.
 */
export function PageLoading({
  variant = "list",
}: {
  /** `detail`: Kopf, Inhaltsspalte und Detail-Panel rechts wie auf Detailseiten. */
  variant?: "list" | "detail"
}) {
  if (variant === "detail") return <DetailLoading />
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

function DetailLoading() {
  return (
    <div
      role="status"
      aria-live="polite"
      className="flex animate-in flex-col gap-6 delay-200 duration-300 fill-mode-both fade-in"
    >
      <span className="sr-only">Seite wird geladen …</span>
      <div
        aria-hidden
        className="flex flex-wrap items-end justify-between gap-3 pb-2"
      >
        <div className="flex flex-col gap-2">
          <Skeleton className="h-8 w-72 max-w-full" />
          <Skeleton className="h-4 w-96 max-w-full" />
        </div>
        <Skeleton className="h-9 w-36" />
      </div>
      <div
        aria-hidden
        className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]"
      >
        <div className="flex flex-col gap-4">
          <Skeleton className="h-9 w-64 max-w-full" />
          <div className="flex flex-col gap-3 rounded-xl border bg-card p-5">
            {[70, 92, 84, 60, 88].map((width) => (
              <Skeleton
                key={width}
                className="h-4"
                style={{ width: `${width}%` }}
              />
            ))}
          </div>
          <Skeleton className="h-40 w-full rounded-xl" />
        </div>
        <div className="flex flex-col gap-3 rounded-xl border bg-card p-4 max-lg:hidden">
          {Array.from({ length: 6 }, (_, i) => (
            <div key={i} className="flex items-center justify-between gap-4">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-4 w-28" />
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
