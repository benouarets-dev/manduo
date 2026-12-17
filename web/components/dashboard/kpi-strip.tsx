import Link from "next/link"

import type { FinanceDashboard } from "@/lib/api"
import { formatCents } from "@/lib/money"
import { cn } from "@/lib/utils"

const monthName = new Intl.DateTimeFormat("de-DE", { month: "long" })

type Cell = {
  label: string
  value: string
  note: string
  href: string
  tone?: "danger"
}

/**
 * Die Kennzahlenleiste der Übersicht: eine durchgehende Leiste mit Hairline-Trennern statt
 * einzelner Karten. Jede Zahl führt zu ihrer Liste.
 */
export function KpiStrip({
  dashboard,
  now = new Date(),
}: {
  dashboard: FinanceDashboard
  now?: Date
}) {
  const rechnungen = (n: number) => (n === 1 ? "1 Rechnung" : `${n} Rechnungen`)
  const cells: Cell[] = [
    {
      label: "Offene Posten",
      value: formatCents(dashboard.openGrossCents),
      note: rechnungen(dashboard.openCount),
      href: "/invoices",
    },
    {
      label: "Überfällig",
      value: formatCents(dashboard.overdueGrossCents),
      note:
        dashboard.overdueCount > 0
          ? rechnungen(dashboard.overdueCount)
          : "Nichts überfällig",
      href: "/invoices",
      tone: dashboard.overdueCount > 0 ? "danger" : undefined,
    },
    {
      label: `Umsatz ${monthName.format(now)}`,
      value: formatCents(dashboard.currentMonthRevenueNetCents),
      note: "Netto, laufender Monat",
      href: "/invoices",
    },
    {
      label:
        dashboard.period === "year"
          ? `Umsatz ${dashboard.year}`
          : "Umsatz 12 Monate",
      value: formatCents(dashboard.revenueNetCents),
      note: `Netto · ${dashboard.invoiceCount} Rechnungen`,
      href: "/reporting",
    },
  ]
  return (
    <section
      aria-label="Kennzahlen"
      className="grid grid-cols-2 overflow-hidden rounded-xl border bg-card lg:grid-cols-4"
    >
      {cells.map((cell, i) => (
        <Link
          key={cell.label}
          href={cell.href}
          className={cn(
            "group flex min-w-0 flex-col gap-1 px-5 py-4 transition-colors hover:bg-muted/60 focus-visible:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset",
            // Trenner: rechts zwischen Spalten, unten zwischen Zeilen (nur zweispaltig)
            i % 2 === 0 && "border-r",
            i < 2 && "border-b lg:border-b-0",
            i === 1 && "lg:border-r",
            i === 2 && "lg:border-r"
          )}
        >
          <span className="truncate text-[13px] text-muted-foreground">
            {cell.label}
          </span>
          <span
            className={cn(
              "truncate text-2xl font-semibold tracking-tight tabular-nums",
              cell.tone === "danger" && "text-destructive"
            )}
          >
            {cell.value}
          </span>
          <span
            className={cn(
              "truncate text-xs text-muted-foreground",
              cell.tone === "danger" && "font-medium text-destructive"
            )}
          >
            {cell.note}
          </span>
        </Link>
      ))}
    </section>
  )
}
