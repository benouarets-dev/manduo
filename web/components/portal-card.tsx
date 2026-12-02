import { ManduoLogo } from "@/components/manduo-brand"

/** Schlichte zentrierte Karte ohne Seitenleiste, zum Beispiel für Anmeldung und Hinweise. */
export function PortalCard({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children?: React.ReactNode
}) {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center bg-background p-6">
      <div className="flex w-full max-w-md flex-col items-center gap-6">
        <ManduoLogo className="h-7 w-auto" />
        <div className="flex w-full flex-col items-center gap-5 rounded-xl border bg-card p-7 text-center shadow-xs">
          <div className="flex flex-col gap-2">
            <h1 className="text-xl font-semibold tracking-tight text-balance">
              {title}
            </h1>
            <p className="text-sm leading-relaxed text-pretty text-muted-foreground">
              {description}
            </p>
          </div>
          {children && <div className="flex w-full flex-col gap-2">{children}</div>}
        </div>
      </div>
    </main>
  )
}
