import { SparklesIcon } from "lucide-react"
import type { Metadata } from "next"
import { cookies } from "next/headers"
import Link from "next/link"

import { sessionStatus } from "@/components/assistant/status"
import {
  assistantModeCookie,
  parseAssistantMode,
} from "@/components/assistant/mode"
import { ModeSwitch } from "@/components/assistant/mode-switch"
import { NewSession } from "@/components/assistant/new-session"
import { UsageMeter } from "@/components/assistant/usage-meter"
import { SidebarCard } from "@/components/detail-panel"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { api, type Schemas } from "@/lib/api"

export const metadata: Metadata = { title: "KI-Assistent" }

const dateTime = new Intl.DateTimeFormat("de-DE", {
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
})

export default async function Page() {
  const status = await api<Schemas["AssistantStatus"]>("/v1/assistant/status")
  const ready = status.available && status.active
  const mode = parseAssistantMode(
    (await cookies()).get(assistantModeCookie)?.value
  )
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
            <h2
              id="sessions"
              className="text-[13px] font-medium text-muted-foreground"
            >
              Deine Aufträge
            </h2>
            {items.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                Noch keine Aufträge. Beschreibe rechts, was erledigt werden
                soll, oder öffne den Assistenten oben rechts auf jeder Seite.
              </p>
            ) : (
              <ul className="-mx-3">
                {items.map((s) => (
                  <li key={s.id}>
                    <Link
                      href={`/assistant/${s.id}`}
                      className="flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none"
                    >
                      <span
                        aria-hidden
                        className={`size-1.5 shrink-0 rounded-full ${sessionStatus[s.status].dot}`}
                      />
                      <span className="min-w-0 flex-1 truncate">{s.title}</span>
                      <span className="hidden shrink-0 text-[12px] text-muted-foreground sm:inline">
                        {sessionStatus[s.status].label}
                      </span>
                      <span className="shrink-0 text-[12px] text-muted-foreground tabular-nums">
                        {dateTime.format(new Date(s.updatedAt))}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </section>
          {/* Unten Luft, damit der schwebende Assistent-Knopf nichts verdeckt. */}
          <aside className="flex flex-col gap-4 pb-16">
            <NewSession />
            <SidebarCard title="Nutzung & Anzeige">
              <div className="flex flex-col gap-5 px-4 pt-1 pb-3">
                <UsageMeter status={status} />
                <ModeSwitch mode={mode} />
              </div>
            </SidebarCard>
          </aside>
        </div>
      )}
    </>
  )
}
