import { FolderKanbanIcon, ListTodoIcon } from "lucide-react"
import type { Metadata } from "next"

import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { ViewDef } from "@/components/database/types"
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
  type Me,
  type Members,
} from "@/lib/api"
import { canWriteSales, optionalFeature } from "@/lib/roles"
import { berlinParts } from "@/lib/time"

export const metadata: Metadata = { title: "Projekte" }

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
  const [me, customers, quotes, board, members] = await Promise.all([
    api<Me>("/v1/me"),
    api<CustomerPage>("/v1/customers?limit=200"),
    api<ExternalQuotePage>("/v1/external-quotes?limit=200"),
    optionalFeature(api<{ items: GlobalTask[] }>("/v1/board")),
    api<Members>("/v1/members"),
  ])
  const db = await loadDatabase("projects")
  return (
    <>
      <PageHeader
        icon={FolderKanbanIcon}
        title="Projekte"
        description="Verwalte Projekte von der Beauftragung bis zur Abrechnung."
        info="Verknüpfte Projekte legst du in der Auftragsliste über „Projekt erstellen“ an. Leistungen über einem Festpreis können als Zusatzleistung erfasst und bei Projektabschluss direkt als Rechnungsentwurf abgerechnet werden."
      >
        <ProjectDialog
          customers={customers.items
            .map(({ id, displayName }) => ({ id, name: displayName }))
            .sort((a, b) => a.name.localeCompare(b.name, "de"))}
          quotes={quotes.items}
        />
      </PageHeader>
      <ObjectDatabase
        object="projects"
        records={db.records}
        total={db.total}
        properties={db.properties}
        defaults={defaults}
        views={db.views}
        bulk={canWriteSales(me) ? { noun: ["Projekt", "Projekte"] } : undefined}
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
