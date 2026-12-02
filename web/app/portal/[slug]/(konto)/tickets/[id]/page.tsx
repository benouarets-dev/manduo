import type { Metadata } from "next"

import { TicketView } from "@/components/collab/ticket-view"
import {
  api,
  load,
  type DocumentPage,
  type MessagePage,
  type Ticket,
} from "@/lib/api"
import { pageNumber, perPage } from "@/lib/paging"
import { canOrder, getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Ticket" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/portal/[slug]/tickets/[id]">) {
  const me = await getPortalMe()
  if (!me) return null
  const [{ id }, query] = await Promise.all([params, searchParams])
  const path = `/v1/portal/tickets/${encodeURIComponent(id)}`
  const [ticket, messages, attachments] = await load(
    Promise.all([
      api<Ticket>(path),
      api<MessagePage>(
        `${path}/messages?limit=${perPage}&page=${pageNumber(query)}`
      ),
      api<DocumentPage>(
        `/v1/portal/documents?limit=200&ticket=${encodeURIComponent(id)}`
      ),
    ])
  )
  return (
    <TicketView
      ticket={ticket}
      messages={messages}
      page={pageNumber(query)}
      attachments={attachments}
      canWrite={canOrder(me)}
    />
  )
}
