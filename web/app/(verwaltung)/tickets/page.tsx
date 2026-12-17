import { InboxIcon, MessagesSquareIcon } from "lucide-react"
import type { Metadata } from "next"

import { TicketDialog, TicketTable } from "@/components/collab/tickets"
import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { ViewDef } from "@/components/database/types"
import { BulkBar, BulkSelection } from "@/components/bulk-selection"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { TabLinks } from "@/components/ui/tabs"
import { api, type CustomerPage, type Me, type TicketPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canTrack } from "@/lib/roles"

export const metadata: Metadata = { title: "Tickets" }

const ticketViews: ViewDef[] = [
  {
    id: "default-status",
    name: "Nach Status",
    layout: "board",
    config: { groupBy: "status" },
  },
  {
    id: "default-priority",
    name: "Nach Priorität",
    layout: "board",
    config: { groupBy: "priority" },
  },
]

const queues = [
  { value: "", label: "Alle Tickets" },
  { value: "new", label: "Neu" },
  { value: "waiting", label: "Wartet auf Kunden" },
  { value: "due", label: "Antwort fällig" },
]

export default async function Page({ searchParams }: PageProps<"/tickets">) {
  const params = await searchParams
  const queue = queues.find(({ value }) => value === params.queue)?.value ?? ""
  const query = new URLSearchParams(pageQuery(params, "tickets"))
  if (queue) query.set("queue", queue)
  const [me, page, customers] = await Promise.all([
    api<Me>("/v1/me"),
    api<TicketPage>(`/v1/tickets?${query}`),
    api<CustomerPage>("/v1/customers?limit=200"),
  ])
  const db = await loadDatabase("tickets")
  return (
    <>
      <PageHeader
        icon={MessagesSquareIcon}
        title="Tickets"
        description="Anliegen deiner Kunden an einem Ort, vom Eingang bis zur Lösung."
      />
      <ObjectDatabase
        object="tickets"
        records={db.records}
        total={db.total}
        properties={db.properties}
        defaults={ticketViews}
        views={db.views}
        newAction={
          <>
            {" "}
            {canTrack(me) && (
              <TicketDialog
                customers={customers.items
                  .map(({ id, displayName }) => ({ id, name: displayName }))
                  .sort((a, b) => a.name.localeCompare(b.name, "de"))}
              />
            )}
          </>
        }
        lead={{
          id: "list",
          name: "Eingang",
          icon: <InboxIcon />,
          content: (
            <div className="flex flex-col gap-4">
              <TabLinks
                label="Ticket-Warteschlangen"
                variant="chips"
                items={queues.map(({ value, label }) => {
                  const next = new URLSearchParams(query)
                  for (const key of [
                    "page",
                    "limit",
                    "search",
                    "status",
                    "archived",
                    "queue",
                  ])
                    next.delete(key)
                  if (typeof params.q === "string" && params.q)
                    next.set("q", params.q)
                  if (value) next.set("queue", value)
                  return {
                    href: next.size ? `/tickets?${next}` : "/tickets",
                    label,
                    active: value === queue,
                  }
                })}
              />
              {queue === "due" && (
                <p className="text-sm text-muted-foreground">
                  Überfällige und heute fällige Erstantworten. Die Frist beträgt
                  24 Stunden ab Eingang.
                </p>
              )}
              <BulkSelection>
                <ListView>
                  <ListToolbar list="tickets" />
                  {canTrack(me) && (
                    <BulkBar
                      entity="tickets"
                      noun={["Ticket", "Tickets"]}
                      archived={params.archived === "true"}
                    />
                  )}
                  <TicketTable
                    tickets={page.items}
                    staff
                    selectable={canTrack(me)}
                  />
                  <Pager total={page.total} />
                </ListView>
              </BulkSelection>
            </div>
          ),
        }}
      />
    </>
  )
}
