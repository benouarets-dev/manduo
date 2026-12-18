"use client"

import * as React from "react"
import { toast } from "sonner"

import { setTicketStatus } from "./actions"
import { ticketStatuses } from "./tickets"
import { priorities } from "@/components/priority-tag"
import type { Members, Ticket } from "@/lib/api"

const select =
  "h-7 max-w-full min-w-0 cursor-pointer rounded-md border border-transparent bg-transparent px-1.5 text-right text-sm font-medium transition-colors hover:border-input hover:bg-accent focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/20 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-60"

/**
 * Status, Priorität und Zuständigkeit direkt im Detail-Panel ändern, wie bei einem Jira-Vorgang.
 * Jede Änderung speichert sofort.
 */
export function TicketField({
  ticket,
  field,
  members = [],
}: {
  ticket: Ticket
  field: "status" | "priority" | "assignee"
  members?: Members["items"]
}) {
  const [pending, startTransition] = React.useTransition()
  const [value, setValue] = React.useState(
    field === "status"
      ? ticket.status
      : field === "priority"
        ? ticket.priority
        : (ticket.assigneeId ?? "")
  )

  function save(next: string) {
    const before = value
    setValue(next)
    startTransition(async () => {
      const result = await setTicketStatus(
        ticket.id,
        ticket.version,
        field === "status" ? (next as Ticket["status"]) : ticket.status,
        field === "priority" ? (next as Ticket["priority"]) : ticket.priority,
        field === "assignee" ? next || null : ticket.assigneeId
      )
      if (result.ok) toast.success("Gespeichert.")
      else {
        setValue(before)
        toast.error(result.error ?? "Das hat nicht funktioniert.")
      }
    })
  }

  const label =
    field === "status"
      ? "Status"
      : field === "priority"
        ? "Priorität"
        : "Zuständig"
  return (
    <select
      aria-label={label}
      value={value}
      disabled={pending}
      onChange={(e) => save(e.target.value)}
      className={select}
    >
      {field === "status" &&
        Object.entries(ticketStatuses).map(([v, [l]]) => (
          <option key={v} value={v}>
            {l}
          </option>
        ))}
      {field === "priority" &&
        Object.entries(priorities).map(([v, l]) => (
          <option key={v} value={v}>
            {l}
          </option>
        ))}
      {field === "assignee" && (
        <>
          <option value="">Nicht zugewiesen</option>
          {members.map((m) => (
            <option key={m.id} value={m.id}>
              {m.name}
            </option>
          ))}
        </>
      )}
    </select>
  )
}
