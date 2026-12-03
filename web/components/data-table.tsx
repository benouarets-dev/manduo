import { InboxIcon } from "lucide-react"

import {
  KumoEmpty,
  KumoTable,
  KumoTableBody,
  KumoTableCell,
  KumoTableHead,
  KumoTableHeader,
  KumoTableRow,
} from "@/components/kumo"
import { RowCheckbox, SelectAllCheckbox } from "@/components/bulk-selection"

function isActionColumn(columns: string[], index: number) {
  if (index !== columns.length - 1) return false
  const label = columns[index]?.trim().toLowerCase()
  return label === "" || label === "aktionen" || label === "aktion"
}

/** Server-rendered table with an empty state (Kumo Table and Empty). */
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
      <KumoEmpty
        size="sm"
        icon={
          <InboxIcon
            aria-hidden="true"
            className="size-8 text-muted-foreground"
          />
        }
        title={empty}
        contents={emptyAction}
        className={embedded ? undefined : "rounded-lg border border-dashed"}
      />
    )
  }
  return (
    <div
      className={
        embedded
          ? "overflow-x-auto"
          : "overflow-x-auto rounded-lg border bg-card"
      }
    >
      <KumoTable
        className={
          embedded
            ? "[&_td:first-child]:pl-4 sm:[&_td:first-child]:pl-5 [&_td:last-child]:pr-4 sm:[&_td:last-child]:pr-5 [&_th:first-child]:pl-4 sm:[&_th:first-child]:pl-5 [&_th:last-child]:pr-4 sm:[&_th:last-child]:pr-5"
            : compact
              ? "[&_td]:p-2.5 [&_th]:p-2.5"
              : undefined
        }
      >
        <KumoTableHeader>
          <KumoTableRow>
            {select && (
              <KumoTableHead className="w-px">
                <SelectAllCheckbox ids={rowKeys} />
              </KumoTableHead>
            )}
            {columns.map((c, i) => (
              <KumoTableHead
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
              </KumoTableHead>
            ))}
          </KumoTableRow>
        </KumoTableHeader>
        <KumoTableBody>
          {rows.map((cells, r) => (
            <KumoTableRow key={rowKeys?.[r] ?? r}>
              {select && (
                <KumoTableCell className="w-px">
                  <RowCheckbox id={rowKeys[r]} />
                </KumoTableCell>
              )}
              {cells.map((cell, c) =>
                isActionColumn(columns, c) ? (
                  <KumoTableCell
                    key={c}
                    className="w-px text-right whitespace-nowrap"
                  >
                    <div className="flex items-center justify-end gap-1">
                      {cell}
                    </div>
                  </KumoTableCell>
                ) : (
                  <KumoTableCell
                    key={c}
                    className={
                      numericColumns.includes(c)
                        ? "text-right whitespace-nowrap tabular-nums"
                        : undefined
                    }
                  >
                    {cell}
                  </KumoTableCell>
                )
              )}
            </KumoTableRow>
          ))}
        </KumoTableBody>
      </KumoTable>
    </div>
  )
}
