"use client"

import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts"

import {
  barChartConfig,
  euroTooltipRow,
  footerSelectClass,
  formatAxisEuro,
} from "@/components/dashboard/finance-dashboard-helpers"
import { InfoHint } from "@/components/info-hint"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import type { FinanceDashboard } from "@/lib/api"
import { formatCents } from "@/lib/money"

export type DashboardNavigate = (next: {
  year?: number
  period?: string
  widgetRange?: string
}) => void

/** Gewinnverlauf mit Diagramm, Zeitraum- und Netto/Brutto-Auswahl. */
export function ProfitSection({
  dashboard,
  todo,
  basis,
  setBasis,
  navigateParams,
}: {
  dashboard: FinanceDashboard
  /** Steht „Zu erledigen“ daneben, nimmt der Verlauf nur drei Spalten ein. */
  todo: boolean
  basis: "net" | "gross"
  setBasis: (basis: "net" | "gross") => void
  navigateParams: DashboardNavigate
}) {
  const isNet = basis === "net"

  const revenueCents = isNet
    ? dashboard.revenueNetCents
    : dashboard.revenueGrossCents
  const expensesCents = isNet
    ? dashboard.expensesNetCents
    : dashboard.expensesGrossCents
  const profitCents = isNet
    ? dashboard.profitNetCents
    : dashboard.profitGrossCents

  const periodSelectValue =
    dashboard.period === "12m" ? "12m" : `year:${dashboard.year}`

  const taxRate = new Intl.NumberFormat("de-DE", {
    style: "percent",
    maximumFractionDigits: 2,
  }).format(dashboard.estimatedProfitTaxBps / 10_000)
  const barData = dashboard.months.map((month) => {
    const beforeTax = isNet ? month.profitNetCents : month.profitGrossCents
    return {
      label: month.label,
      beforeTax: beforeTax / 100,
      afterTax: (beforeTax - month.estimatedProfitTaxCents) / 100,
    }
  })

  return (
    <section
      aria-labelledby="profit-heading"
      className={
        todo
          ? "flex flex-col rounded-xl border bg-card lg:col-span-3"
          : "flex flex-col rounded-xl border bg-card lg:col-span-5"
      }
    >
      <header className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 px-5 pt-4">
        <div className="min-w-0">
          <h2
            id="profit-heading"
            className="flex items-center gap-1.5 text-sm font-semibold"
          >
            Gewinn vor Steuern
            <InfoHint
              title="Gewinn vor Steuern (EÜR)"
              content="Einnahmen aus ausgestellten Rechnungen (inkl. sonstiger Beleg-Einnahmen) abzüglich erfasster Ausgaben und Wareneinsatz im gewählten Zeitraum."
            />
          </h2>
          <div className="mt-1 text-3xl font-semibold tracking-tight tabular-nums">
            {formatCents(profitCents)}
          </div>
          <p className="mt-1 flex flex-wrap items-center gap-x-1.5 text-xs text-muted-foreground">
            <span>
              Nach geschätzten Steuern{" "}
              <span className="font-medium text-foreground tabular-nums">
                {formatCents(profitCents - dashboard.estimatedProfitTaxCents)}
              </span>
            </span>
            <span aria-hidden>·</span>
            <span>
              Steuerabzug ({taxRate}){" "}
              <span className="tabular-nums">
                {formatCents(dashboard.estimatedProfitTaxCents)}
              </span>
            </span>
            <InfoHint
              title="Geschätzte Steuern"
              content={`Manduo berechnet ${taxRate} auf den positiven Nettogewinn des gewählten Zeitraums. Im Diagramm gilt der jeweilige Monat. Der Abzug ist in der Netto- und Bruttoansicht gleich.`}
            />
          </p>
        </div>
        <dl className="flex gap-6 text-right">
          <div>
            <dt className="text-xs text-muted-foreground">Einnahmen</dt>
            <dd className="mt-0.5 text-sm font-semibold tabular-nums">
              {formatCents(revenueCents)}
            </dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">Ausgaben</dt>
            <dd className="mt-0.5 text-sm font-semibold tabular-nums">
              {formatCents(expensesCents)}
            </dd>
          </div>
        </dl>
      </header>

      <div className="px-4 pb-2">
        <ChartContainer config={barChartConfig} className="h-[220px] w-full">
          <BarChart
            data={barData}
            margin={{ top: 10, right: 12, left: 0, bottom: 0 }}
            barGap={4}
          >
            <CartesianGrid
              vertical={false}
              strokeDasharray="3 3"
              className="stroke-border/60"
            />
            <XAxis
              dataKey="label"
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 12 }}
            />
            <YAxis
              tickLine={false}
              axisLine={false}
              width={58}
              tick={{ fontSize: 11 }}
              tickFormatter={formatAxisEuro}
            />
            <ChartTooltip
              cursor={{ fill: "var(--muted)", opacity: 0.4 }}
              content={<ChartTooltipContent formatter={euroTooltipRow} />}
            />
            <Bar
              dataKey="beforeTax"
              fill="var(--color-beforeTax)"
              radius={[4, 4, 0, 0]}
              maxBarSize={28}
            />
            <Bar
              dataKey="afterTax"
              fill="var(--color-afterTax)"
              radius={[4, 4, 0, 0]}
              maxBarSize={28}
            />
          </BarChart>
        </ChartContainer>
        <div className="flex flex-wrap items-center justify-center gap-x-5 gap-y-2 px-2 pb-3 text-xs text-muted-foreground">
          <span className="flex items-center gap-1.5">
            <span className="size-2.5 rounded-sm bg-(--chart-1)" /> Vor Steuern
          </span>
          <span className="flex items-center gap-1.5">
            <span className="size-2.5 rounded-sm bg-(--chart-2)" /> Nach
            geschätzten Steuern
          </span>
        </div>
      </div>

      <div className="flex min-h-14 flex-wrap items-center justify-between gap-3 border-t px-5 py-2.5">
        <Select
          value={periodSelectValue}
          onValueChange={(val) => {
            if (!val) return
            if (val === "12m") {
              navigateParams({ period: "12m" })
            } else if (val.startsWith("year:")) {
              const yr = Number.parseInt(val.slice(5), 10)
              if (Number.isFinite(yr)) {
                navigateParams({ period: "year", year: yr })
              }
            }
          }}
        >
          <SelectTrigger
            aria-label="Zeitraum des Diagramms"
            size="sm"
            className={footerSelectClass}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="12m">Letzte 12 Monate</SelectItem>
            {dashboard.availableYears.map((yr) => (
              <SelectItem key={yr} value={`year:${yr}`}>
                Geschäftsjahr {yr}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <ToggleGroup
          aria-label="Betragsbasis"
          variant="outline"
          size="sm"
          spacing={0}
          value={[basis]}
          onValueChange={(values) => {
            const next = values[0]
            if (next === "net" || next === "gross") setBasis(next)
          }}
        >
          <ToggleGroupItem value="net">Netto</ToggleGroupItem>
          <ToggleGroupItem value="gross">Brutto</ToggleGroupItem>
        </ToggleGroup>
      </div>
    </section>
  )
}
