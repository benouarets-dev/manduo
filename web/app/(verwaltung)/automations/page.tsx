import { PlusIcon, WorkflowIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { ActiveSwitch } from "@/components/automations/flow-actions"
import {
  describeTrigger,
  runStatus,
  templates,
  type Definition,
} from "@/components/automations/model"
import { PageHeader } from "@/components/page-header"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { api, type Me, type Schemas } from "@/lib/api"
import { canManage } from "@/lib/roles"

export const metadata: Metadata = { title: "Automatisierungen" }

const dateTime = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "short",
  timeStyle: "short",
})

export default async function Page() {
  const me = await api<Me>("/v1/me")
  if (!canManage(me)) {
    return (
      <>
        <PageHeader icon={WorkflowIcon} title="Automatisierungen" />
        <p className="text-sm text-muted-foreground">
          Automatisierungen verwalten Inhaber und Admins.
        </p>
      </>
    )
  }
  const [{ items }, catalog] = await Promise.all([
    api<{ items: Schemas["Automation"][] }>("/v1/automations"),
    api<Schemas["AutomationCatalog"]>("/v1/automations/catalog"),
  ])

  return (
    <>
      <PageHeader
        icon={WorkflowIcon}
        title="Automatisierungen"
        info="Flows reagieren auf Ereignisse in Manduo, eingehende Webhooks oder Zeitpläne und führen Schritte aus: Bedingungen, Wartezeiten, Manduo-Aktionen und HTTP-Aufrufe, etwa an n8n."
      >
        <Button
          nativeButton={false}
          data-shortcut="new"
          render={<Link href="/automations/new" />}
        >
          <PlusIcon aria-hidden /> Neuer Flow
        </Button>
      </PageHeader>

      {items.length === 0 ? (
        <section aria-labelledby="templates" className="space-y-3">
          <h2 id="templates" className="text-sm font-semibold">
            Mit einer Vorlage starten
          </h2>
          <div className="grid gap-3 md:grid-cols-2">
            {templates.map((t) => (
              <Link
                key={t.key}
                href={`/automations/new?template=${t.key}`}
                className="rounded-lg border p-4 transition-colors hover:bg-muted/50"
              >
                <p className="font-medium">{t.name}</p>
                <p className="mt-1 text-sm text-muted-foreground">
                  {t.description}
                </p>
              </Link>
            ))}
          </div>
        </section>
      ) : (
        <div className="overflow-x-auto rounded-lg border">
          <table className="w-full text-sm">
            <thead className="bg-muted/50 text-left text-xs text-muted-foreground">
              <tr>
                <th className="px-3 py-2 font-medium">Flow</th>
                <th className="px-3 py-2 font-medium">Auslöser</th>
                <th className="px-3 py-2 font-medium">Letzter Lauf</th>
                <th className="px-3 py-2 font-medium">7 Tage</th>
                <th className="px-3 py-2 font-medium">Status</th>
              </tr>
            </thead>
            <tbody>
              {items.map((flow) => (
                <tr key={flow.id} className="border-t">
                  <td className="px-3 py-2">
                    <Link
                      href={`/automations/${flow.id}`}
                      className="font-medium text-link underline-offset-4 hover:underline"
                    >
                      {flow.name}
                    </Link>
                    {flow.description && (
                      <p className="max-w-sm truncate text-xs text-muted-foreground">
                        {flow.description}
                      </p>
                    )}
                  </td>
                  <td className="px-3 py-2 text-muted-foreground">
                    {flow.definition &&
                      describeTrigger(flow.definition as Definition, catalog)}
                  </td>
                  <td className="px-3 py-2 whitespace-nowrap">
                    {flow.lastRun ? (
                      <span className="flex items-center gap-2">
                        <Badge variant={runStatus[flow.lastRun.status].variant}>
                          {runStatus[flow.lastRun.status].label}
                        </Badge>
                        <span className="text-xs text-muted-foreground">
                          {dateTime.format(new Date(flow.lastRun.createdAt))}
                        </span>
                      </span>
                    ) : (
                      <span className="text-muted-foreground">–</span>
                    )}
                  </td>
                  <td className="px-3 py-2 whitespace-nowrap text-muted-foreground">
                    {flow.runsLast7Days ?? 0}
                    {(flow.failedLast7Days ?? 0) > 0 && (
                      <span className="text-destructive">
                        {" "}
                        · {flow.failedLast7Days} fehlgeschlagen
                      </span>
                    )}
                  </td>
                  <td className="px-3 py-2">
                    <ActiveSwitch flow={flow} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}
