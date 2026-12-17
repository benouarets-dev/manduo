import { PublicFooter, PublicHeader } from "@/components/public-header"
import { ActivityIcon, CheckCircle2Icon, AlertTriangleIcon } from "lucide-react"
import type { Metadata } from "next"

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
      <PublicHeader current="/status" />

      <main
        id="main-content"
        className="mx-auto flex max-w-4xl flex-col gap-8 px-6 py-12"
      >
        <div className="flex items-center justify-between gap-4 rounded-xl border bg-card p-6">
          <div className="flex items-center gap-4">
            {ok ? (
              <CheckCircle2Icon
                aria-hidden
                className="size-8 text-foreground"
              />
            ) : (
              <AlertTriangleIcon
                aria-hidden
                className="size-8 text-foreground"
              />
            )}
            <div>
              <h1 className="text-xl font-semibold text-balance sm:text-2xl">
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

        <section
          aria-label="Systemkomponenten"
          className="rounded-xl border bg-card"
        >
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
                <Badge
                  variant={
                    comp.status === "operational" ? "success" : "warning"
                  }
                >
                  {comp.status === "operational"
                    ? "Verfügbar"
                    : "Beeinträchtigt"}
                </Badge>
              </li>
            ))}
          </ul>
        </section>
      </main>
      <PublicFooter current="/status" />
    </div>
  )
}
