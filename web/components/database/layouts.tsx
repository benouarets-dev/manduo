"use client"

import {
  ArrowDownIcon,
  ArrowUpIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
} from "lucide-react"
import Link from "next/link"
import * as React from "react"

import { RowCheckbox, SelectAllCheckbox } from "@/components/bulk-selection"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

import { groups } from "./logic"
import type { DbRecord, Property, Sort } from "./types"
import { Tag, Value } from "./value"

/**
 * Tabelle: Titel vorn, Kopfzeilen sortieren mit einem Klick. Mit `selectable` steht davor eine
 * Checkbox-Spalte für Sammelaktionen (braucht einen umgebenden `BulkSelection`-Rahmen).
 */
export function TableLayout({
  records,
  properties,
  sorts,
  onSort,
  selectable = false,
}: {
  records: DbRecord[]
  properties: Property[]
  sorts: Sort[]
  onSort: (field: string) => void
  selectable?: boolean
}) {
  const head = (key: string, label: string, numeric = false) => {
    const sort = sorts[0]?.field === key ? sorts[0] : undefined
    return (
      <th
        key={key}
        scope="col"
        aria-sort={
          sort ? (sort.dir === "asc" ? "ascending" : "descending") : undefined
        }
        className={cn(
          "h-9 border-b px-3 text-left text-xs font-normal whitespace-nowrap text-muted-foreground",
          numeric && "text-right"
        )}
      >
        <button
          type="button"
          onClick={() => onSort(key)}
          className="inline-flex min-h-6 items-center gap-1 rounded-sm hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/35 focus-visible:outline-none"
        >
          {label}
          {sort &&
            (sort.dir === "asc" ? (
              <ArrowUpIcon aria-hidden className="size-3" />
            ) : (
              <ArrowDownIcon aria-hidden className="size-3" />
            ))}
        </button>
      </th>
    )
  }
  return (
    <div className="relative overflow-x-auto">
      <table className="w-full border-collapse text-sm">
        <thead>
          <tr>
            {selectable && (
              <th scope="col" className="h-9 w-px border-b pr-0 pl-3">
                <SelectAllCheckbox ids={records.map((r) => r.id)} />
              </th>
            )}
            {head("title", "Name")}
            {properties.map((p) =>
              head(p.key, p.name, p.type === "number" || p.type === "currency")
            )}
          </tr>
        </thead>
        <tbody>
          {records.map((r) => (
            <tr key={r.id} className="group border-b hover:bg-muted/50">
              {selectable && (
                <td className="w-px py-2 pr-0 pl-3 align-middle">
                  <RowCheckbox id={r.id} label={r.title} />
                </td>
              )}
              <td className="max-w-80 px-3 py-2">
                <Link
                  href={r.href}
                  className="block truncate font-medium underline-offset-4 group-hover:underline"
                >
                  {r.title}
                </Link>
              </td>
              {properties.map((p) => (
                <td
                  key={p.key}
                  className={cn(
                    "max-w-64 px-3 py-2 whitespace-nowrap",
                    (p.type === "number" || p.type === "currency") &&
                      "text-right"
                  )}
                >
                  <Value property={p} value={r.props[p.key]} />
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/**
 * Board: eine Spalte je Option. Ist die Gruppierung ein eigenes Feld, lassen sich Karten zwischen
 * den Spalten ziehen (oder per Tastatur über das Menü der Karte verschieben).
 */
export function BoardLayout({
  records,
  properties,
  groupBy,
  onMove,
}: {
  records: DbRecord[]
  properties: Property[]
  groupBy: Property
  onMove?: (record: DbRecord, value: string | null) => void
}) {
  const [over, setOver] = React.useState<string | null>(null)
  const columns = groups(records, groupBy)
  const shown = properties.filter((p) => p.key !== groupBy.key).slice(0, 3)
  return (
    <div className="relative flex gap-3 overflow-x-auto pb-2">
      {columns.map((column) => {
        const key = column.value ?? "__none__"
        return (
          <section
            key={key}
            aria-label={column.label}
            onDragOver={(e) => {
              if (!onMove) return
              e.preventDefault()
              setOver(key)
            }}
            onDragLeave={() => setOver(null)}
            onDrop={(e) => {
              setOver(null)
              const id = e.dataTransfer.getData("text/plain")
              const record = records.find((r) => r.id === id)
              if (record && onMove) onMove(record, column.value)
            }}
            className={cn(
              "flex w-72 shrink-0 flex-col gap-2 rounded-lg bg-muted/40 p-2 transition-colors",
              over === key && "bg-accent"
            )}
          >
            <header className="flex items-center gap-2 px-1 pt-0.5">
              <Tag dot={!groupBy.custom}>{column.label}</Tag>
              <span className="text-xs text-muted-foreground tabular-nums">
                {column.records.length}
              </span>
            </header>
            {column.records.map((r) => (
              <div
                key={r.id}
                draggable={!!onMove}
                onDragStart={(e) => e.dataTransfer.setData("text/plain", r.id)}
                className="group/card relative flex flex-col gap-1.5 rounded-md border bg-card px-3 py-2.5 text-sm shadow-[0_1px_2px_oklch(0_0_0/0.04)] transition-colors focus-within:ring-3 focus-within:ring-ring/35 hover:bg-accent/60"
              >
                <Link
                  href={r.href}
                  draggable={false}
                  className="font-medium outline-none after:absolute after:inset-0"
                >
                  {r.title}
                </Link>
                {/* Eigenschaften nebeneinander, damit Karten kompakt bleiben. */}
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1 empty:hidden">
                  {shown.map((p) =>
                    r.props[p.key] === undefined ||
                    r.props[p.key] === null ||
                    r.props[p.key] === "" ? null : (
                      <span
                        key={p.key}
                        className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground"
                      >
                        <Value property={p} value={r.props[p.key]} />
                      </span>
                    )
                  )}
                </div>
                {onMove && (
                  // Alternative zum Ziehen (WCAG 2.5.7): Spalte per Auswahl wechseln.
                  <select
                    aria-label={`${groupBy.name} von „${r.title}“ ändern`}
                    value={String(r.props[groupBy.key] ?? "")}
                    onChange={(e) => onMove(r, e.target.value || null)}
                    className="relative z-10 h-6 w-fit max-w-full rounded-sm border border-input bg-background px-1 text-xs text-muted-foreground opacity-0 transition-opacity group-focus-within/card:opacity-100 group-hover/card:opacity-100 focus:opacity-100 pointer-coarse:opacity-100"
                  >
                    {columns.map((c) => (
                      <option key={c.value ?? ""} value={c.value ?? ""}>
                        {c.label}
                      </option>
                    ))}
                  </select>
                )}
              </div>
            ))}
            {column.records.length === 0 && (
              <p className="px-1 py-2 text-xs text-muted-foreground">
                {onMove ? "Karten hierher ziehen" : "Keine Einträge"}
              </p>
            )}
          </section>
        )
      })}
    </div>
  )
}

const monthLabel = new Intl.DateTimeFormat("de-DE", {
  month: "long",
  year: "numeric",
})
const weekdays = ["Mo", "Di", "Mi", "Do", "Fr", "Sa", "So"]

function iso(d: Date) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`
}

/** Kalender: Monatsraster, Einträge am Tag ihres Datumsfelds. */
export function CalendarLayout({
  records,
  dateField,
}: {
  records: DbRecord[]
  dateField: Property
}) {
  const [month, setMonth] = React.useState(() => {
    const now = new Date()
    return new Date(now.getFullYear(), now.getMonth(), 1)
  })
  const start = new Date(month)
  start.setDate(1 - ((month.getDay() + 6) % 7))
  const days = Array.from({ length: 42 }, (_, i) => {
    const d = new Date(start)
    d.setDate(start.getDate() + i)
    return d
  })
  const byDay = new Map<string, DbRecord[]>()
  for (const r of records) {
    const v = r.props[dateField.key]
    if (typeof v !== "string") continue
    const key = v.slice(0, 10)
    byDay.set(key, [...(byDay.get(key) ?? []), r])
  }
  const today = iso(new Date())
  const unscheduled = records.filter(
    (r) => typeof r.props[dateField.key] !== "string"
  ).length
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-2">
        <h3 className="min-w-40 text-sm font-semibold capitalize">
          {monthLabel.format(month)}
        </h3>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Vorheriger Monat"
          onClick={() =>
            setMonth(new Date(month.getFullYear(), month.getMonth() - 1, 1))
          }
        >
          <ChevronLeftIcon aria-hidden />
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            const now = new Date()
            setMonth(new Date(now.getFullYear(), now.getMonth(), 1))
          }}
        >
          Heute
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Nächster Monat"
          onClick={() =>
            setMonth(new Date(month.getFullYear(), month.getMonth() + 1, 1))
          }
        >
          <ChevronRightIcon aria-hidden />
        </Button>
        {unscheduled > 0 && (
          <span className="ml-auto text-xs text-muted-foreground">
            {unscheduled} ohne {dateField.name}
          </span>
        )}
      </div>
      <div className="grid grid-cols-7 overflow-hidden rounded-lg border text-sm">
        {weekdays.map((d) => (
          <div
            key={d}
            className="border-b px-2 py-1.5 text-xs text-muted-foreground"
          >
            {d}
          </div>
        ))}
        {days.map((d, i) => {
          const key = iso(d)
          const items = byDay.get(key) ?? []
          return (
            <div
              key={key}
              className={cn(
                "flex min-h-24 flex-col gap-1 p-1.5",
                i % 7 !== 6 && "border-r",
                i < 35 && "border-b",
                d.getMonth() !== month.getMonth() && "bg-muted/30"
              )}
            >
              <span
                className={cn(
                  "self-end rounded-full px-1.5 text-xs tabular-nums",
                  key === today
                    ? "bg-primary text-primary-foreground"
                    : "text-muted-foreground"
                )}
              >
                {d.getDate()}
              </span>
              {items.slice(0, 3).map((r) => (
                <Link
                  key={r.id}
                  href={r.href}
                  className="truncate rounded-sm bg-muted px-1.5 py-0.5 text-xs hover:bg-accent"
                >
                  {r.title}
                </Link>
              ))}
              {items.length > 3 && (
                <span className="px-1.5 text-xs text-muted-foreground">
                  +{items.length - 3} weitere
                </span>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}
