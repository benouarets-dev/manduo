import { ChevronLeftIcon, ChevronRightIcon, DownloadIcon } from "lucide-react"
import Link from "next/link"

import { DataTable } from "@/components/data-table"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import type { PrintCustomerMonth, PrintMonthReport } from "@/lib/api"
import { formatCents } from "@/lib/money"

const monthName = new Intl.DateTimeFormat("de-DE", {
  month: "long",
  year: "numeric",
  timeZone: "UTC",
})

/** Monat im Format YYYY-MM verschieben. */
export function shiftMonth(month: string, by: number) {
  const [y, m] = month.split("-").map(Number)
  const d = new Date(Date.UTC(y, m - 1 + by, 1))
  return d.toISOString().slice(0, 7)
}

/** Monatswahl und CSV-Export für den Seitenkopf. */
export function PrintReportActions({
  month,
  current,
}: {
  month: string
  current: string
}) {
  const [y, m] = month.split("-").map(Number)
  return (
    <>
      <ButtonGroup aria-label="Monat">
        <Button
          variant="outline"
          size="icon"
          aria-label="Vormonat"
          nativeButton={false}
          render={
            <Link href={`/print?tab=report&month=${shiftMonth(month, -1)}`} />
          }
        >
          <ChevronLeftIcon aria-hidden />
        </Button>
        <Button variant="outline" className="w-40 cursor-default" tabIndex={-1}>
          {monthName.format(new Date(Date.UTC(y, m - 1, 1)))}
        </Button>
        <Button
          variant="outline"
          size="icon"
          aria-label="Folgemonat"
          disabled={month >= current}
          nativeButton={false}
          render={
            month >= current ? undefined : (
              <Link href={`/print?tab=report&month=${shiftMonth(month, 1)}`} />
            )
          }
        >
          <ChevronRightIcon aria-hidden />
        </Button>
      </ButtonGroup>
      <Button
        variant="outline"
        nativeButton={false}
        render={<a href={`/print/report?month=${month}`} download />}
      >
        <DownloadIcon aria-hidden /> CSV exportieren
      </Button>
    </>
  )
}

function row(m: PrintCustomerMonth, total = false) {
  const cls = total ? "font-medium" : undefined
  return [
    total ? (
      <span key="c" className={cls}>
        {m.customer}
      </span>
    ) : (
      <Link
        key="c"
        href={`/customers/${m.customerId}`}
        className="hover:underline"
      >
        {m.customer}
      </Link>
    ),
    <span key="j" className={cls}>
      {m.jobs}
    </span>,
    <span key="p" className={cls}>
      {m.pages}
    </span>,
    <span key="po" className={cls}>
      {formatCents(m.postageCents)}
    </span>,
    <span key="t" className={cls}>
      {formatCents(m.totalCents)}
    </span>,
    <span key="ch" className={cls}>
      {formatCents(m.chargedCents)}
    </span>,
    <span key="b" className={cls}>
      {formatCents(m.balanceCents)}
    </span>,
  ]
}

/** Auswertung eines Monats je Kunde: Aufträge, Seiten, Porto, Umsatz und Guthaben. */
export function PrintReport({ report }: { report: PrintMonthReport }) {
  const rows = report.items.map((m) => row(m))
  if (rows.length > 0) rows.push(row(report.totals, true))
  return (
    <DataTable
      columns={[
        "Kunde",
        "Aufträge",
        "Seiten",
        "Porto",
        "Gesamt",
        "Abgebucht",
        "Guthaben",
      ]}
      numericColumns={[1, 2, 3, 4, 5, 6]}
      rowKeys={[
        ...report.items.map((m) => m.customerId),
        ...(rows.length > 0 ? ["totals"] : []),
      ]}
      rows={rows}
      empty="In diesem Monat wurde nichts gedruckt."
    />
  )
}
