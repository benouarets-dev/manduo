import { MessagesSquareIcon } from "lucide-react"

import { DetailSheet } from "@/components/detail-sheet"
import { closeTicket, reply } from "./actions"
import { Conversation } from "./conversation"
import { TicketSidebar } from "./ticket-sidebar"
import { TicketStatusGroup } from "./ticket-status-group"
import { ActionForm } from "@/components/action-form"
import { TicketMails } from "@/components/mail/ticket-mails"
import { PageHeader } from "@/components/page-header"
import type {
  DocumentPage,
  MailMessage,
  Members,
  MessagePage,
  Ticket,
} from "@/lib/api"

export function TicketView({
  ticket,
  messages,
  page,
  attachments,
  canWrite,
  properties,
  staff,
}: {
  ticket: Ticket
  messages: MessagePage
  page: number
  attachments: DocumentPage
  canWrite: boolean
  /** Eigene Felder des Tickets (offenes Datenmodell), im Detail-Panel. */
  properties?: React.ReactNode
  /** Nur in der Verwaltung. */
  staff?: {
    members: Members["items"]
    mails?: { items: MailMessage[]; unassigned: MailMessage[] }
  }
}) {
  const archived = ticket.archivedAt !== null
  return (
    <>
      <PageHeader
        icon={MessagesSquareIcon}
        title={ticket.subject}
        description={`${ticket.number} · ${ticket.customer}`}
      >
        {staff && canWrite && (
          <TicketStatusGroup ticket={ticket} archived={archived} />
        )}
        {!staff && canWrite && !archived && ticket.status !== "closed" && (
          <ActionForm
            action={closeTicket.bind(null, ticket.id)}
            submit="Schließen"
            variant="outline"
          />
        )}
      </PageHeader>
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(17rem,20rem)]">
        <div className="flex min-w-0 flex-col gap-5">
          <Conversation
            messages={messages}
            page={page}
            staff={!!staff}
            action={
              canWrite && !archived ? reply.bind(null, ticket.id) : undefined
            }
            realtime={{ scope: "ticket", id: ticket.id }}
          />
          {staff?.mails && (
            <TicketMails
              ticketId={ticket.id}
              mails={staff.mails.items}
              unassigned={staff.mails.unassigned}
              canWrite={canWrite}
            />
          )}
        </div>
        <DetailSheet>
          <TicketSidebar
            ticket={ticket}
            attachments={attachments}
            staff={!!staff}
            editable={!!staff && canWrite && !archived}
            members={staff?.members}
            properties={properties}
          />
        </DetailSheet>
      </div>
    </>
  )
}
