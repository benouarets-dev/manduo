import Link from "next/link"
import { ActivityIcon, CheckCircle2Icon, AlertTriangleIcon } from "lucide-react"
import type { Metadata } from "next"

import { ManduoLogo } from "@/components/manduo-brand"
import { Badge } from "@/components/ui/badge"
import { publicApi, type PublicStatus } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

export const metadata: Metadata = { title: "Systemstatus" }
export const dynamic = "force-dynamic"

export default async function Page() {
  const status = await publicApi<PublicStatus>("/v1/status").catch(
    (): PublicStatus => ({
      status: "degraded",
      checkedAt: new Date().toISOString(),
      components: [
        { name: "API", status: "degraded" },
        { name: "PostgreSQL", status: "degraded" },
      ],
    })
  )
  const ok = status.status === "operational"

  return (
    <div className="min-h-screen bg-background">
      <header className="border-b bg-card">
        <div className="mx-auto flex max-w-4xl items-center justify-between px-6 py-4">
          <Link href="/" aria-label="Manduo Startseite">
            <ManduoLogo className="h-6 w-auto" />
          </Link>
          <nav aria-label="Öffentliche Navigation" className="flex items-center gap-4 text-sm">
            <Link href="/register" className="text-muted-foreground hover:text-foreground">
              Registrieren
            </Link>
            <Link href="/help" className="text-muted-foreground hover:text-foreground">
              Hilfe
            </Link>
            <Link href="/legal" className="text-muted-foreground hover:text-foreground">
              Rechtliches
            </Link>
          </nav>
        </div>
      </header>

      <main id="main-content" className="mx-auto flex max-w-4xl flex-col gap-8 px-6 py-12">
        <div className="flex items-center justify-between gap-4 rounded-xl border bg-card p-6">
          <div className="flex items-center gap-4">
            {ok ? (
              <CheckCircle2Icon aria-hidden className="size-8 text-emerald-600" />
            ) : (
              <AlertTriangleIcon aria-hidden className="size-8 text-amber-600" />
            )}
            <div>
              <h1 className="text-2xl font-semibold">
                {ok
                  ? "Alle Systeme arbeiten störungsfrei"
                  : "Eingeschränkter Betrieb erkannt"}
              </h1>
              <p className="text-sm text-muted-foreground">
                Letzte Live-Prüfung: {formatDateTime(status.checkedAt)}
              </p>
            </div>
          </div>
          <Badge variant={ok ? "success" : "warning"}>
            <ActivityIcon aria-hidden className="size-3.5" />
            {ok ? "Operational" : "Beeinträchtigt"}
          </Badge>
        </div>

        <section aria-label="Systemkomponenten" className="rounded-xl border bg-card">
          <ul className="divide-y">
            {status.components.map((comp) => (
              <li
                key={comp.name}
                className="flex items-center justify-between px-6 py-4"
              >
                <div>
                  <p className="font-medium">{comp.name}</p>
                  {typeof comp.latencyMs === "number" && (
                    <p className="text-xs text-muted-foreground tabular-nums">
                      Antwortzeit: {comp.latencyMs} ms
                    </p>
                  )}
                </div>
                <Badge variant={comp.status === "operational" ? "success" : "warning"}>
                  {comp.status === "operational" ? "Verfügbar" : "Beeinträchtigt"}
                </Badge>
              </li>
            ))}
          </ul>
        </section>
      </main>
    </div>
  )
}
