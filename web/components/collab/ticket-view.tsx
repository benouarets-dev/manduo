import { MessagesSquareIcon } from "lucide-react"

import { closeTicket, reply, updateTicket } from "./actions"
import { Conversation } from "./conversation"
import { TicketSidebar } from "./ticket-sidebar"
import { TicketStatusGroup } from "./ticket-status-group"
import { ticketStatuses } from "./tickets"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { TicketMails } from "@/components/mail/ticket-mails"
import { SelectField } from "@/components/field"
import { PageHeader } from "@/components/page-header"
import { priorities } from "@/components/priority-tag"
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
  /** Eigene Felder des Tickets (offenes Datenmodell), unter dem Seitenkopf. */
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
        description={ticket.number}
      >
        {staff && canWrite && !archived && (
          <CreateDialog
            key={ticket.version}
            outline
            trigger="Bearbeiten"
            title={ticket.number}
            action={updateTicket.bind(null, ticket.id, ticket.version)}
            submit="Speichern"
          >
            <SelectField
              name="status"
              label="Status"
              defaultValue={ticket.status}
            >
              {Object.entries(ticketStatuses).map(([value, [label]]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectField>
            <SelectField
              name="priority"
              label="Priorität"
              defaultValue={ticket.priority}
            >
              {Object.entries(priorities).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectField>
            <SelectField
              name="assigneeId"
              label="Zuständig"
              defaultValue={ticket.assigneeId ?? ""}
            >
              <option value="">Niemand</option>
              {staff.members.map((member) => (
                <option key={member.id} value={member.id}>
                  {member.name}
                </option>
              ))}
            </SelectField>
          </CreateDialog>
        )}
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
      {properties}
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
        <TicketSidebar
          ticket={ticket}
          attachments={attachments}
          staff={!!staff}
        />
      </div>
    </>
  )
}
