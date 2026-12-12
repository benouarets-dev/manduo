import Link from "next/link"

import { createTicket } from "./actions"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { SelectField, TextAreaField, TextField } from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import { priorities, PriorityTag } from "@/components/priority-tag"
import { Badge } from "@/components/ui/badge"
import type { Ticket } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

const ticketTypes = {
  support: "Support",
  bug: "Fehler",
  message: "Nachricht",
  billing: "Rechnungsfrage",
} as const

export function TicketTypeTag({ type }: { type: Ticket["type"] }) {
  return <Badge variant="secondary">{ticketTypes[type]}</Badge>
}

export const ticketStatuses = {
  open: ["Offen", "default"],
  in_progress: ["In Bearbeitung", "warning"],
  waiting: ["Wartet auf Kunde", "secondary"],
  closed: ["Geschlossen", "success"],
} as const

export function TicketStatus({
  ticket,
  staff,
}: {
  ticket: Ticket
  staff?: boolean
}) {
  const [label, variant] = ticketStatuses[ticket.status]
  return (
    <span className="flex flex-wrap justify-end gap-1">
      <Badge variant={variant}>
        {ticket.status === "waiting" && !staff ? "Wartet auf dich" : label}
      </Badge>
      {ticket.archivedAt && <Badge variant="secondary">Archiviert</Badge>}
    </span>
  )
}

export function TicketDialog({
  customers,
  preset,
}: {
  /** In der Verwaltung; im Portal gilt der eigene Kunde. */
  customers?: { id: string; name: string }[]
  preset?: "bug" | "billing"
}) {
  return (
    <CreateDialog
      trigger="Neues Ticket"
      title={
        preset === "bug"
          ? "Störung melden"
          : preset === "billing"
            ? "Rechnung klären"
            : "Neues Ticket"
      }
      action={createTicket}
      submit="Senden"
      defaultOpen={Boolean(preset)}
    >
      <IdempotencyKey />
      {customers && (
        <SelectField name="customerId" label="Kunde" required>
          <option value="">Bitte wählen</option>
          {customers.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </SelectField>
      )}
      <div className="flex flex-wrap gap-4">
        {preset ? (
          <input type="hidden" name="type" value={preset} />
        ) : (
          <SelectField name="type" label="Art">
            {Object.entries(ticketTypes).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </SelectField>
        )}
        <SelectField name="priority" label="Priorität" defaultValue="medium">
          {Object.entries(priorities).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </SelectField>
      </div>
      <TextField name="subject" label="Betreff" required />
      <TextAreaField
        name="body"
        label={
          preset === "bug"
            ? "Was funktioniert nicht?"
            : preset === "billing"
              ? "Frage zur Rechnung"
              : "Nachricht"
        }
        hint={
          preset === "bug"
            ? "Beschreibe den betroffenen Dienst und seit wann die Störung auftritt."
            : preset === "billing"
              ? "Nenne nach Möglichkeit die Rechnungsnummer."
              : undefined
        }
        maxLength={10000}
        required
      />
    </CreateDialog>
  )
}

export function TicketTable({
  tickets,
  staff,
  selectable = false,
}: {
  tickets: Ticket[]
  staff?: boolean
  /** Checkboxen für Sammelaktionen (im BulkSelection-Rahmen). */
  selectable?: boolean
}) {
  return (
    <DataTable
      selectable={selectable}
      rowKeys={tickets.map((t) => t.id)}
      columns={[
        "Ticket",
        ...(staff ? ["Kunde", "Zuständig", "Erstantwort bis"] : []),
        "Art",
        "Priorität",
        "Status",
        "Geändert",
      ]}
      empty="Keine Tickets gefunden."
      rows={tickets.map((ticket) => [
        <Link
          key="n"
          href={`/tickets/${ticket.id}`}
          className="grid min-w-36 gap-0.5 whitespace-normal hover:underline"
        >
          <span className="font-medium text-kumo-link">{ticket.subject}</span>
          <span className="text-xs text-muted-foreground">{ticket.number}</span>
        </Link>,
        ...(staff
          ? [
              ticket.customer,
              ticket.assignee ?? "–",
              ticket.responseDueAt ? formatDateTime(ticket.responseDueAt) : "–",
            ]
          : []),
        <TicketTypeTag key="t" type={ticket.type} />,
        <PriorityTag key="p" priority={ticket.priority} />,
        <TicketStatus key="s" ticket={ticket} staff={staff} />,
        formatDateTime(ticket.updatedAt),
      ])}
    />
  )
}
