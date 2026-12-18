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
}) {
  const select = selectable && rowKeys !== undefined
  if (rows.length === 0) {
    return (
      <ListEmpty message={empty} action={emptyAction} embedded={embedded} />
    )
  }
  return (
    <TableViewport embedded={embedded}>
      <Table
        className={
          embedded
            ? "[&_td:first-child]:pl-4 sm:[&_td:first-child]:pl-5 [&_td:last-child]:pr-4 sm:[&_td:last-child]:pr-5 [&_th:first-child]:pl-4 sm:[&_th:first-child]:pl-5 [&_th:last-child]:pr-4 sm:[&_th:last-child]:pr-5"
            : compact
              ? "[&_td]:p-2.5 [&_th]:p-2.5"
              : undefined
        }
      >
        <TableHeader>
          <TableRow>
            {select && (
              <TableHead className="w-px">
                <SelectAllCheckbox ids={rowKeys} />
              </TableHead>
            )}
            {columns.map((c, i) => (
              <TableHead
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
        <TableBody>
          {rows.map((cells, r) => (
            <TableRow key={rowKeys?.[r] ?? r}>
              {select && (
                <TableCell className="w-px">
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
                    key={c}
                    className="w-px text-right whitespace-nowrap"
                  >
                    <div className="flex items-center justify-end gap-1">
                      {cell}
                    </div>
                  </TableCell>
                ) : (
                  <TableCell
                    key={c}
                    className={
                      numericColumns.includes(c)
                        ? "text-right whitespace-nowrap tabular-nums"
                        : undefined
                    }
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
