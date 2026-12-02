import { MessagesSquareIcon } from "lucide-react"
import type { Metadata } from "next"

import { TicketDialog, TicketTable } from "@/components/collab/tickets"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { api, type TicketPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canOrder, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Tickets" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/tickets">) {
  const me = await getPortalMe()
  if (!me) return null
  const page = await api<TicketPage>(
    `/v1/portal/tickets?${pageQuery(await searchParams, "tickets")}`
  )
  return (
    <>
      <PageHeader
        icon={MessagesSquareIcon}
        title="Tickets"
        description={`Support und Nachrichten an ${me.tenant}.`}
      >
        {canOrder(me) && <TicketDialog />}
      </PageHeader>
      <ListView>
        <ListToolbar list="tickets" />
        <TicketTable tickets={page.items} />
        <Pager total={page.total} />
      </ListView>
    </>
  )
}
