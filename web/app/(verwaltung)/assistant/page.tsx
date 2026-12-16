import { SparklesIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { sessionStatus } from "@/components/assistant/status"
import { NewSession } from "@/components/assistant/new-session"
import { UsageMeter } from "@/components/assistant/usage-meter"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { api, type Schemas } from "@/lib/api"

export const metadata: Metadata = { title: "KI-Assistent" }

const dateTime = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "short",
  timeStyle: "short",
})

export default async function Page() {
  const status = await api<Schemas["AssistantStatus"]>("/v1/assistant/status")
  const ready = status.available && status.active
  const { items } = ready
    ? await api<{ items: Schemas["AssistantSession"][] }>(
        "/v1/assistant/sessions"
      )
    : { items: [] }

  return (
    <>
      <PageHeader
        icon={SparklesIcon}
        title="KI-Assistent"
        description="Erledigt Aufgaben selbstständig bis zum Entwurf. Festsetzen, Versenden und Löschen bleiben bei dir."
        info="Der Assistent arbeitet mit deinen Rechten. Lesen und Entwürfe anlegen darf er selbst; Notizen, Aufgaben und neue Kunden legt er erst nach deiner Freigabe an. Bei Fragen und Freigaben bekommst du eine Benachrichtigung."
      />
      {!status.available ? (
        <p className="text-sm text-muted-foreground">
          Der KI-Dienst ist auf dieser Installation noch nicht angebunden.
        </p>
      ) : !status.active ? (
        <div className="max-w-xl space-y-3 rounded-lg border p-4 text-sm">
          <p className="font-medium">{status.name}</p>
          <p className="text-muted-foreground">
            {status.paymentPending
              ? "Die Buchung ist eingegangen. Der Assistent wird freigeschaltet, sobald die Rechnung bezahlt ist."
              : status.description}
          </p>
          <Button
            size="sm"
            nativeButton={false}
            render={<Link href="/settings?tab=subscription" />}
          >
            {status.paymentPending ? "Zum Abo" : "Im Abo hinzubuchen"}
          </Button>
        </div>
      ) : (
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
          <section aria-labelledby="sessions" className="min-w-0 space-y-3">
            <h2 id="sessions" className="text-sm font-semibold">
              Deine Aufträge
            </h2>
            {items.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                Noch keine Aufträge. Beschreibe rechts, was erledigt werden
                soll, oder öffne den Assistenten oben rechts auf jeder Seite.
              </p>
            ) : (
              <ul className="divide-y rounded-lg border">
                {items.map((s) => (
                  <li key={s.id}>
                    <Link
                      href={`/assistant/${s.id}`}
                      className="flex items-center gap-3 px-4 py-3 text-sm hover:bg-muted/50"
                    >
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium">
                          {s.title}
                        </span>
                        <span className="text-xs text-muted-foreground">
                          {dateTime.format(new Date(s.updatedAt))}
                        </span>
                      </span>
                      <Badge variant={sessionStatus[s.status].variant}>
                        {sessionStatus[s.status].label}
                      </Badge>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </section>
          <aside className="space-y-4">
            <NewSession />
            <div className="rounded-lg border p-4">
              <UsageMeter status={status} />
            </div>
          </aside>
        </div>
      )}
    </>
  )
}
