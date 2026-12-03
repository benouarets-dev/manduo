import { MessagesSquareIcon } from "lucide-react"
import type { Metadata } from "next"

import { TicketDialog, TicketTable } from "@/components/collab/tickets"
import { BulkBar, BulkSelection } from "@/components/bulk-selection"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { api, type CustomerPage, type Me, type TicketPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canTrack } from "@/lib/roles"

export const metadata: Metadata = { title: "Tickets" }

export default async function Page({ searchParams }: PageProps<"/tickets">) {
  const params = await searchParams
  const [me, page, customers] = await Promise.all([
    api<Me>("/v1/me"),
    api<TicketPage>(`/v1/tickets?${pageQuery(params, "tickets")}`),
    api<CustomerPage>("/v1/customers?limit=200"),
  ])
  return (
    <>
      <PageHeader icon={MessagesSquareIcon} title="Tickets">
        {canTrack(me) && (
          <TicketDialog
            customers={customers.items
              .map(({ id, displayName }) => ({ id, name: displayName }))
              .sort((a, b) => a.name.localeCompare(b.name, "de"))}
          />
        )}
      </PageHeader>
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
          <TicketTable tickets={page.items} staff selectable={canTrack(me)} />
          <Pager total={page.total} />
        </ListView>
      </BulkSelection>
    </>
  )
}
