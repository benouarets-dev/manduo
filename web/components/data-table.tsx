import { InboxIcon } from "lucide-react"
import * as React from "react"

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { RowCheckbox, SelectAllCheckbox } from "@/components/bulk-selection"
import { ListEmptyMessage } from "@/components/list-empty-message"
import { TableViewport } from "@/components/table-viewport"
import { cn } from "@/lib/utils"

/** Sichtbarer Text eines Zelleninhalts, etwa „RE-2026-0001“ aus einem Link. */
function textOf(node: React.ReactNode): string {
  if (node === null || node === undefined || typeof node === "boolean")
    return ""
  if (typeof node === "string" || typeof node === "number") return String(node)
  if (Array.isArray(node)) return node.map(textOf).join(" ")
  if (React.isValidElement<{ children?: React.ReactNode }>(node))
    return textOf(node.props.children)
  return ""
}

function isActionColumn(columns: string[], index: number) {
  if (index !== columns.length - 1) return false
  const label = columns[index]?.trim().toLowerCase()
  return label === "" || label === "aktionen" || label === "aktion"
}

export function ListEmpty({
  message,
  action,
  embedded = false,
}: {
  message: string
  action?: React.ReactNode
  embedded?: boolean
}) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center gap-3 px-6 py-12 text-center",
        !embedded && "rounded-xl border border-dashed"
      )}
    >
      <ListEmptyMessage
        message={message}
        action={action}
        icon={
          <span className="flex size-10 items-center justify-center rounded-full bg-muted text-muted-foreground">
            <InboxIcon aria-hidden className="size-5" />
          </span>
        }
      />
    </div>
  )
}

/** Server-rendered table with an empty state. */
export function DataTable({
  columns,
  rows,
  rowKeys,
  empty,
  emptyAction,
  compact = false,
  embedded = false,
  numericColumns = [],
  hiddenColumnLabels = [],
  selectable = false,
  cards = true,
  cardTitle = 0,
}: {
  columns: string[]
  rows: React.ReactNode[][]
  rowKeys?: string[]
  empty: string
  emptyAction?: React.ReactNode
  compact?: boolean
  embedded?: boolean
  numericColumns?: number[]
  hiddenColumnLabels?: number[]
  /** Checkbox je Zeile für Sammelaktionen; braucht rowKeys und einen BulkSelection-Rahmen. */
  selectable?: boolean
  /** Unter 640 px jede Zeile als Karte (Titel, Felder mit Beschriftung, Aktionen oben rechts). */
  cards?: boolean
  /** Spalte, die in der Kartenansicht als Titel oben steht (Standard: erste Spalte). */
  cardTitle?: number
}) {
  const select = selectable && rowKeys !== undefined
  if (rows.length === 0) {
    return (
      <ListEmpty message={empty} action={emptyAction} embedded={embedded} />
    )
  }
  const hasActions = columns.some((_, i) => isActionColumn(columns, i))
  const firstData = cardTitle
  // Kartenansicht am Handy: Raster je Zeile statt Tabellenspalten.
  const card = cards
    ? {
        table:
          "max-sm:block max-sm:[&_tbody]:block max-sm:[&_td]:min-w-0! max-sm:[&_td]:p-0! max-sm:[&_td]:whitespace-normal",
        head: "max-sm:hidden",
        row: cn(
          "max-sm:grid max-sm:gap-x-3 max-sm:gap-y-1.5 max-sm:px-4 max-sm:py-3.5",
          select
            ? "max-sm:grid-cols-[auto_minmax(0,1fr)_auto]"
            : "max-sm:grid-cols-[minmax(0,1fr)_auto]"
        ),
        select:
          "max-sm:col-start-1 max-sm:row-span-full max-sm:w-auto! max-sm:pt-0.5",
        title: cn(
          "max-sm:block max-sm:p-0 max-sm:font-medium",
          select ? "max-sm:col-start-2" : "max-sm:col-start-1",
          "max-sm:row-start-1"
        ),
        field: cn(
          "max-sm:flex max-sm:items-baseline max-sm:justify-between max-sm:gap-4 max-sm:p-0 max-sm:text-right max-sm:before:shrink-0 max-sm:before:text-left max-sm:before:text-muted-foreground max-sm:before:content-[attr(data-label)]",
          select ? "max-sm:col-start-2" : "max-sm:col-start-1",
          hasActions && "max-sm:col-span-2"
        ),
        unlabeled: cn(
          "max-sm:block max-sm:p-0",
          select ? "max-sm:col-start-2" : "max-sm:col-start-1",
          hasActions && "max-sm:col-span-2"
        ),
        actions: "max-sm:col-start-[-2] max-sm:row-start-1 max-sm:p-0",
      }
    : null
  return (
    <TableViewport embedded={embedded}>
      <Table
        // Explizite Rollen: Safari verwirft die Tabellensemantik, sobald die Karten-
        // ansicht die Elemente per CSS umstellt (VoiceOver am iPhone).
        role={card ? "table" : undefined}
        className={cn(
          embedded
            ? "[&_td:first-child]:pl-4 sm:[&_td:first-child]:pl-5 [&_td:last-child]:pr-4 sm:[&_td:last-child]:pr-5 [&_th:first-child]:pl-4 sm:[&_th:first-child]:pl-5 [&_th:last-child]:pr-4 sm:[&_th:last-child]:pr-5"
            : compact
              ? "[&_td]:p-2.5 [&_th]:p-2.5"
              : undefined,
          card?.table
        )}
      >
        <TableHeader
          className={card?.head}
          role={card ? "rowgroup" : undefined}
        >
          <TableRow role={card ? "row" : undefined}>
            {select && (
              <TableHead
                role={card ? "columnheader" : undefined}
                className="w-px"
              >
                <SelectAllCheckbox ids={rowKeys} />
              </TableHead>
            )}
            {columns.map((c, i) => (
              <TableHead
                role={card ? "columnheader" : undefined}
                key={i}
                className={
                  isActionColumn(columns, i)
                    ? "w-px text-right whitespace-nowrap"
                    : numericColumns.includes(i)
                      ? "text-right whitespace-nowrap"
                      : undefined
                }
              >
                {c === "" && isActionColumn(columns, i) ? (
                  <span className="sr-only">Aktionen</span>
                ) : hiddenColumnLabels.includes(i) ? (
                  <span className="sr-only">{c}</span>
                ) : (
                  c
                )}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody role={card ? "rowgroup" : undefined}>
          {rows.map((cells, r) => (
            <TableRow
              role={card ? "row" : undefined}
              key={rowKeys?.[r] ?? r}
              className={card?.row}
            >
              {select && (
                <TableCell
                  role={card ? "cell" : undefined}
                  className={cn("w-px", card?.select)}
                >
                  <RowCheckbox
                    id={rowKeys[r]}
                    // Erste aussagekräftige Zelle als Name, damit Screenreader die Zeile nennen.
                    label={
                      cells
                        .map((cell) => textOf(cell).replace(/\s+/g, " ").trim())
                        .find((text) => text && text !== "–")
                        ?.slice(0, 80) || undefined
                    }
                  />
                </TableCell>
              )}
              {cells.map((cell, c) =>
                isActionColumn(columns, c) ? (
                  <TableCell
                    role={card ? "cell" : undefined}
                    key={c}
                    className={cn(
                      "w-px text-right whitespace-nowrap",
                      card?.actions
                    )}
                  >
                    <div className="flex items-center justify-end gap-1">
                      {cell}
                    </div>
                  </TableCell>
                ) : (
                  <TableCell
                    role={card ? "cell" : undefined}
                    key={c}
                    data-label={
                      c === firstData || hiddenColumnLabels.includes(c)
                        ? undefined
                        : columns[c]
                    }
                    className={cn(
                      numericColumns.includes(c) &&
                        "text-right whitespace-nowrap tabular-nums",
                      card &&
                        (c === firstData
                          ? card.title
                          : hiddenColumnLabels.includes(c) || !columns[c]
                            ? card.unlabeled
                            : card.field)
                    )}
                  >
                    {cell}
                  </TableCell>
                )
              )}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableViewport>
  )
}
