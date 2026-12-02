"use client"

import { ChevronDownIcon, ChevronRightIcon } from "lucide-react"
import { useState } from "react"

import { DataTable } from "@/components/data-table"
import { Button } from "@/components/ui/button"

type BookingRows = {
  id: string
  label: string
  booking: React.ReactNode[]
  mailboxes: { id: string; cells: React.ReactNode[] }[]
}

export function LicenseAssignmentTable({ groups }: { groups: BookingRows[] }) {
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set())

  const rows = groups.flatMap(({ id, label, booking, mailboxes }) => {
    const expanded = !collapsed.has(id)
    const row = [
      <div
        key="booking"
        className="flex h-10 items-center gap-1 [&>div]:whitespace-nowrap"
      >
        {mailboxes.length > 0 ? (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-expanded={expanded}
            aria-label={`Postfächer für ${label} ${expanded ? "ausblenden" : "anzeigen"}`}
            onClick={() =>
              setCollapsed((current) => {
                const next = new Set(current)
                if (next.has(id)) next.delete(id)
                else next.add(id)
                return next
              })
            }
          >
            {expanded ? (
              <ChevronDownIcon aria-hidden />
            ) : (
              <ChevronRightIcon aria-hidden />
            )}
          </Button>
        ) : (
          <span aria-hidden className="w-7 shrink-0" />
        )}
        {booking[0]}
      </div>,
      ...booking.slice(1),
    ]
    return [{ id, cells: row }, ...(expanded ? mailboxes : [])]
  })

  return (
    <DataTable
      columns={["Name", "Zugewiesen", "E-Mail-Adresse", "Status", ""]}
      hiddenColumnLabels={[2]}
      empty="Keine passenden Lizenzbuchungen gefunden."
      rows={rows.map(({ cells }) => cells)}
      rowKeys={rows.map(({ id }) => id)}
    />
  )
}
