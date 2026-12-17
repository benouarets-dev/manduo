import { FolderKanbanIcon, ListTodoIcon } from "lucide-react"
import type { Metadata } from "next"

import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { DbRecord, Property, ViewDef } from "@/components/database/types"
import { PageHeader } from "@/components/page-header"
import {
  GlobalBoard,
  type GlobalTask,
} from "@/components/projects/global-board"
import { ProjectDialog } from "@/components/projects/project-dialog"
import {
  api,
  type CustomerPage,
  type ExternalQuotePage,
  type Members,
  type ProjectPage,
} from "@/lib/api"
import { optionalFeature } from "@/lib/roles"
import { berlinParts } from "@/lib/time"

export const metadata: Metadata = { title: "Projekte" }

const properties: Property[] = [
  {
    key: "status",
    name: "Status",
    type: "select",
    options: ["open", "completed"],
    labels: { open: "Offen", completed: "Abgeschlossen" },
  },
  { key: "customer", name: "Kunde", type: "text" },
  { key: "number", name: "Nummer", type: "text" },
  {
    key: "billing",
    name: "Abrechnung",
    type: "select",
    options: ["fixed", "hourly"],
    labels: { fixed: "Festpreis", hourly: "Nach Aufwand" },
  },
  { key: "hours", name: "Abrechenbare Stunden", type: "number" },
  { key: "budget", name: "Budget", type: "currency" },
  { key: "created", name: "Angelegt", type: "date" },
]

const defaults: ViewDef[] = [
  { id: "default-all", name: "Alle Projekte", layout: "table", config: {} },
  {
    id: "default-status",
    name: "Nach Status",
    layout: "board",
    config: { groupBy: "status" },
  },
]

export default async function Page() {
  const [page, customers, quotes, board, members] = await Promise.all([
    api<ProjectPage>("/v1/projects?limit=200"),
    api<CustomerPage>("/v1/customers?limit=200"),
    api<ExternalQuotePage>("/v1/external-quotes?limit=200"),
    optionalFeature(api<{ items: GlobalTask[] }>("/v1/board")),
    api<Members>("/v1/members"),
  ])
  const records: DbRecord[] = page.items.map((p) => ({
    id: p.id,
    title: p.title,
    href: `/projects/${p.id}`,
    props: {
      status: p.status,
      customer: p.customer,
      number: p.number,
      billing: p.billing,
      hours:
        p.billableMinutes === null
          ? undefined
          : Math.round((p.billableMinutes / 60) * 100) / 100,
      budget: p.budgetCents ?? undefined,
      created: p.createdAt.slice(0, 10),
    },
  }))
  const db = await loadDatabase("projects", records)
  return (
    <>
      <PageHeader
        icon={FolderKanbanIcon}
        title="Projekte"
        description="Verwalte Projekte von der Beauftragung bis zur Abrechnung."
        info="Verknüpfte Projekte legst du in der Auftragsliste über „Projekt erstellen“ an. Leistungen über einem Festpreis können als Zusatzleistung erfasst und bei Projektabschluss direkt als Rechnungsentwurf abgerechnet werden."
      />
      <ObjectDatabase
        object="projects"
        records={db.records}
        total={page.total}
        properties={[...properties, ...db.custom]}
        defaults={defaults}
        views={db.views}
        newAction={
          <ProjectDialog
            customers={customers.items
              .map(({ id, displayName }) => ({ id, name: displayName }))
              .sort((a, b) => a.name.localeCompare(b.name, "de"))}
            quotes={quotes.items}
          />
        }
        extra={[
          {
            id: "tasks",
            name: "Aufgaben",
            icon: <ListTodoIcon />,
            content: (
              <GlobalBoard
                tasks={board?.items ?? []}
                members={members.items}
                today={berlinParts(new Date()).date}
              />
            ),
          },
        ]}
      />
    </>
  )
}
