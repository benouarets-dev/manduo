import { InboxIcon, MessagesSquareIcon } from "lucide-react"
import type { Metadata } from "next"

import { TicketDialog, TicketTable } from "@/components/collab/tickets"
import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { DbRecord, Property, ViewDef } from "@/components/database/types"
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

const ticketProperties: Property[] = [
  {
    key: "status",
    name: "Status",
    type: "select",
    options: ["open", "in_progress", "waiting", "closed"],
    labels: {
      open: "Offen",
      in_progress: "In Bearbeitung",
      waiting: "Wartet auf Kunden",
      closed: "Erledigt",
    },
  },
  {
    key: "priority",
    name: "Priorität",
    type: "select",
    options: ["high", "medium", "low"],
    labels: { high: "Hoch", medium: "Mittel", low: "Niedrig" },
  },
  {
    key: "type",
    name: "Art",
    type: "select",
    options: ["support", "bug", "message", "billing"],
    labels: {
      support: "Support",
      bug: "Fehler",
      message: "Nachricht",
      billing: "Abrechnung",
    },
  },
  { key: "customer", name: "Kunde", type: "text" },
  { key: "assignee", name: "Bearbeitung", type: "text" },
  { key: "number", name: "Nummer", type: "text" },
  { key: "created", name: "Eingang", type: "date" },
  { key: "due", name: "Antwort fällig", type: "date" },
]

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
  const [me, page, customers, all] = await Promise.all([
    api<Me>("/v1/me"),
    api<TicketPage>(`/v1/tickets?${query}`),
    api<CustomerPage>("/v1/customers?limit=200"),
    api<TicketPage>("/v1/tickets?limit=200"),
  ])
  const db = await loadDatabase(
    "tickets",
    all.items.map((t): DbRecord => ({
      id: t.id,
      title: t.subject,
      href: `/tickets/${t.id}`,
      props: {
        status: t.status,
        priority: t.priority,
        type: t.type,
        customer: t.customer,
        assignee: t.assignee ?? undefined,
        number: `#${t.number}`,
        created: t.createdAt.slice(0, 10),
        due: t.responseDueAt?.slice(0, 10),
      },
    }))
  )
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
        total={all.total}
        properties={[...ticketProperties, ...db.custom]}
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
