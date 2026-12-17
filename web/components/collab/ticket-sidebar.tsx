import {
  Building2Icon,
  CalendarDaysIcon,
  CircleDotIcon,
  Clock3Icon,
  DownloadIcon,
  FileIcon,
  FlagIcon,
  FolderKanbanIcon,
  PaperclipIcon,
  TagIcon,
  UserRoundIcon,
  UserRoundCheckIcon,
} from "lucide-react"
import Link from "next/link"

import { TicketStatus, TicketTypeTag } from "./tickets"
import { PriorityTag } from "@/components/priority-tag"
import { TicketField } from "./ticket-fields"
import type { DocumentPage, Members, Ticket } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatSize } from "@/lib/size"
import { Detail, SidebarCard } from "@/components/detail-panel"

export { Detail, SidebarCard }

export function TicketSidebar({
  ticket,
  attachments,
  staff,
  editable = false,
  members,
  properties,
}: {
  ticket: Ticket
  attachments: DocumentPage
  staff: boolean
  /** Status, Priorität und Zuständig direkt im Panel ändern. */
  editable?: boolean
  members?: Members["items"]
  /** Eigene Felder (offenes Datenmodell) unter den festen Angaben. */
  properties?: React.ReactNode
}) {
  return (
    <aside
      aria-label="Ticketdetails"
      className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-16"
    >
      <SidebarCard title="Details">
        <dl className="px-4 pb-2">
          <Detail icon={CircleDotIcon} label="Status">
            {editable ? (
              <TicketField ticket={ticket} field="status" />
            ) : (
              <TicketStatus ticket={ticket} staff={staff} />
            )}
          </Detail>
          <Detail icon={TagIcon} label="Art">
            <TicketTypeTag type={ticket.type} />
          </Detail>
          <Detail icon={FlagIcon} label="Priorität">
            {editable ? (
              <TicketField ticket={ticket} field="priority" />
            ) : (
              <PriorityTag priority={ticket.priority} />
            )}
          </Detail>
          {staff && (
            <Detail icon={UserRoundCheckIcon} label="Zuständig">
              {editable ? (
                <TicketField
                  ticket={ticket}
                  field="assignee"
                  members={members}
                />
              ) : ticket.assignee ? (
                ticket.assignee
              ) : (
                <span className="text-muted-foreground">Nicht zugewiesen</span>
              )}
            </Detail>
          )}
          <Detail
            icon={UserRoundIcon}
            label="Erstellt von"
            tooltip={ticket.author}
          >
            <span className="block truncate">{ticket.author}</span>
          </Detail>
          {staff && (
            <Detail icon={Building2Icon} label="Kunde">
              <Link
                className="text-link hover:underline"
                href={`/customers/${ticket.customerId}`}
              >
                {ticket.customer}
              </Link>
            </Detail>
          )}
          {ticket.project && (
            <Detail icon={FolderKanbanIcon} label="Projekt">
              {ticket.projectId ? (
                <Link
                  className="text-link hover:underline"
                  href={`/projects/${ticket.projectId}`}
                >
                  {ticket.project}
                </Link>
              ) : (
                ticket.project
              )}
            </Detail>
          )}
          <Detail icon={CalendarDaysIcon} label="Erstellt">
            <time className="tabular-nums" dateTime={ticket.createdAt}>
              {formatDateTime(ticket.createdAt)}
            </time>
          </Detail>
          <Detail icon={Clock3Icon} label="Aktualisiert">
            <time className="tabular-nums" dateTime={ticket.updatedAt}>
              {formatDateTime(ticket.updatedAt)}
            </time>
          </Detail>
        </dl>
        {properties && (
          <div className="border-t px-2.5 pt-2 pb-2">
            <h3 className="px-1.5 pb-1 text-xs font-medium text-muted-foreground">
              Weitere Felder
            </h3>
            {properties}
          </div>
        )}
      </SidebarCard>
      {attachments.total > 0 && (
        <SidebarDocuments title="Anhänge" documents={attachments} />
      )}
    </aside>
  )
}

export function SidebarDocuments({
  title,
  documents,
}: {
  title: string
  documents: DocumentPage
}) {
  return (
    <SidebarCard icon={PaperclipIcon} title={title} count={documents.total}>
      <ul className="px-2 pb-2">
        {documents.items.map((document) => (
          <li key={document.id}>
            <a
              href={`/documents/${document.id}/file`}
              download
              aria-label={`${document.name} herunterladen`}
              className="group flex min-w-0 items-center gap-2.5 rounded-xl px-2 py-2.5 text-sm transition-colors hover:bg-muted focus-visible:outline-offset-[-2px]"
            >
              <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                <FileIcon aria-hidden className="size-4" />
              </span>
              <span className="flex min-w-0 flex-1 flex-col">
                <span title={document.name} className="truncate font-medium">
                  {document.name}
                </span>
                <span className="text-xs text-muted-foreground">
                  {formatSize(document.size)}
                </span>
              </span>
              <DownloadIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground group-hover:text-foreground"
              />
            </a>
          </li>
        ))}
      </ul>
    </SidebarCard>
  )
}
