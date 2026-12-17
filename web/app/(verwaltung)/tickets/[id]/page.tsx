import type { Metadata } from "next"

import { TicketView } from "@/components/collab/ticket-view"
import {
  api,
  load,
  type DocumentPage,
  type MailMessage,
  type Me,
  type Members,
  type MessagePage,
  type Ticket,
} from "@/lib/api"
import { pageNumber, perPage } from "@/lib/paging"
import { canManage, canTrack } from "@/lib/roles"
import { ObjectProperties } from "@/components/objects/object-properties"

export const metadata: Metadata = { title: "Ticket" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/tickets/[id]">) {
  const [{ id }, query] = await Promise.all([params, searchParams])
  const path = `/v1/tickets/${encodeURIComponent(id)}`
  const [me, ticket, messages, attachments, members, mails, unassigned] =
    await load(
      Promise.all([
        api<Me>("/v1/me"),
        api<Ticket>(path),
        api<MessagePage>(
          `${path}/messages?limit=${perPage}&page=${pageNumber(query)}`
        ),
        api<DocumentPage>(
          `/v1/documents?limit=200&ticket=${encodeURIComponent(id)}`
        ),
        api<Members>("/v1/members"),
        api<{ items: MailMessage[] }>(
          `/v1/mail-messages?limit=200&ticket=${encodeURIComponent(id)}`
        ),
        api<{ items: MailMessage[] }>(
          "/v1/mail-messages?limit=200&assignment=unassigned"
        ),
      ])
    )
  return (
    <TicketView
      ticket={ticket}
      messages={messages}
      page={pageNumber(query)}
      attachments={attachments}
      canWrite={canTrack(me)}
      properties={
        <ObjectProperties
          object="tickets"
          id={id}
          canManage={canManage(me)}
          compact
        />
      }
      staff={{
        members: members.items,
        mails: { items: mails.items, unassigned: unassigned.items },
      }}
    />
  )
}
