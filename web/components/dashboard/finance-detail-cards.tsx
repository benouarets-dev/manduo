"use client"

import {
  ArrowDownRightIcon,
  ArrowUpRightIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
} from "lucide-react"
import * as React from "react"
import { Cell, Pie, PieChart } from "recharts"

import {
  DashboardCard,
  DashboardCardLink,
  DashboardEmpty,
} from "@/components/dashboard/dashboard-card"
import {
  activityIcon,
  CUSTOMER_COLORS,
  euroTooltipRow,
  EXPENSE_COLORS,
  footerSelectClass,
  formatActivityDate,
} from "@/components/dashboard/finance-dashboard-helpers"
import { Button } from "@/components/ui/button"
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
import type { DashboardActivity, FinanceDashboard } from "@/lib/api"
import { formatCents } from "@/lib/money"

/** Top 5 Kunden und Top 5 Ausgaben als Ringdiagramme. */
export function TopSharesRow({
  dashboard,
  isNet,
  widgetRangeSelect,
}: {
  dashboard: FinanceDashboard
  isNet: boolean
  widgetRangeSelect: React.ReactNode
}) {
  // Top 5 Kunden & Top 5 Ausgaben
  const topCustomersData = React.useMemo(
    () =>
      dashboard.topCustomers.map((c, idx) => ({
        name: c.name,
        cents: isNet ? c.netCents : c.grossCents,
        value: Math.max(0, (isNet ? c.netCents : c.grossCents) / 100),
        color: CUSTOMER_COLORS[idx % CUSTOMER_COLORS.length],
      })),
    [dashboard.topCustomers, isNet]
  )
  const topCustomersTotalCents = topCustomersData.reduce(
    (sum, item) => sum + item.cents,
    0
  )

  const topExpensesData = React.useMemo(
    () =>
      dashboard.topExpenseCategories.map((c, idx) => ({
        name: c.category,
        cents: isNet ? c.netCents : c.grossCents,
        value: Math.max(0, (isNet ? c.netCents : c.grossCents) / 100),
        color: EXPENSE_COLORS[idx % EXPENSE_COLORS.length],
      })),
    [dashboard.topExpenseCategories, isNet]
  )
  const topExpensesTotalCents = topExpensesData.reduce(
    (sum, item) => sum + item.cents,
    0
  )

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
      {(
        [
          {
            title: "Top 5 Kunden",
            data: topCustomersData,
            totalCents: topCustomersTotalCents,
            empty: "Keine Umsätze im ausgewählten Zeitraum.",
            href: "/customers",
            link: "Alle Kunden anzeigen",
          },
          {
            title: "Top 5 Ausgaben",
            data: topExpensesData,
            totalCents: topExpensesTotalCents,
            empty: "Keine Ausgaben im ausgewählten Zeitraum.",
            href: "/expenses",
            link: "Alle Belege anzeigen",
          },
        ] as const
      ).map((card) => (
        <DashboardCard
          key={card.title}
          title={card.title}
          footerStart={widgetRangeSelect}
          footerEnd={
            <DashboardCardLink href={card.href}>{card.link}</DashboardCardLink>
          }
        >
          {card.data.length === 0 ? (
            <DashboardEmpty>{card.empty}</DashboardEmpty>
          ) : (
            <div className="grid flex-1 grid-cols-1 items-center gap-4 sm:grid-cols-[200px_1fr]">
              <div className="relative mx-auto h-[190px] w-[190px]">
                <ChartContainer
                  config={{}}
                  className="aspect-square h-[190px] w-[190px]"
                >
                  <PieChart>
                    <Pie
                      data={[...card.data]}
                      dataKey="value"
                      nameKey="name"
                      cx="50%"
                      cy="50%"
                      innerRadius={58}
                      outerRadius={86}
                      paddingAngle={2}
                      isAnimationActive={false}
                    >
                      {card.data.map((entry) => (
                        <Cell key={entry.name} fill={entry.color} />
                      ))}
                    </Pie>
                    <ChartTooltip
                      content={
                        <ChartTooltipContent
                          hideLabel
                          formatter={euroTooltipRow}
                        />
                      }
                    />
                  </PieChart>
                </ChartContainer>
                <div className="pointer-events-none absolute inset-0 flex items-center justify-center text-center">
                  <span className="text-sm font-bold tabular-nums">
                    {formatCents(card.totalCents)}
                  </span>
                </div>
              </div>

              <ul className="space-y-2 text-sm">
                {card.data.map((item) => (
                  <li
                    key={item.name}
                    className="flex items-center justify-between gap-2"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span
                        className="size-2.5 shrink-0 rounded-xs"
                        style={{ backgroundColor: item.color }}
                      />
                      <span className="truncate text-muted-foreground">
                        {item.name}
                      </span>
                    </span>
                    <span className="shrink-0 font-medium tabular-nums">
                      {formatCents(item.cents)}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </DashboardCard>
      ))}
    </div>
  )
}

/** Produkte & Dienstleistungen mit den höchsten und geringsten Umsätzen. */
export function ProductsCard({
  dashboard,
  widgetRangeSelect,
}: {
  dashboard: FinanceDashboard
  widgetRangeSelect: React.ReactNode
}) {
  return (
    <DashboardCard
      title="Produkte & Dienstleistungen"
      footerStart={widgetRangeSelect}
      footerEnd={
        <DashboardCardLink href="/articles">
          Alle Produkte ansehen
        </DashboardCardLink>
      }
    >
      <div className="space-y-3">
        {(
          [
            [
              ArrowUpRightIcon,
              "Höchste Umsätze (Netto)",
              dashboard.topProducts,
            ],
            [
              ArrowDownRightIcon,
              "Geringster Umsatz (Netto)",
              dashboard.lowestProducts,
            ],
          ] as const
        )
          .filter(([, , items], index) => index === 0 || items.length > 0)
          .map(([Icon, label, items]) => (
            <div
              key={label}
              className="border-t pt-3 first:border-t-0 first:pt-0"
            >
              <div className="mb-2 flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                <Icon className="size-3.5" />
                <span>{label}</span>
              </div>
              {items.length === 0 ? (
                <div className="py-2 text-sm text-muted-foreground">
                  Noch keine verkauften Positionen im Zeitraum.
                </div>
              ) : (
                <div className="divide-y">
                  {items.map((p) => (
                    <div
                      key={p.name}
                      className="flex items-center justify-between gap-3 py-2.5 first:pt-1 last:pb-0"
                    >
                      <div className="min-w-0">
                        <div className="truncate text-sm font-semibold">
                          {p.name}
                        </div>
                        <div className="text-xs text-muted-foreground">
                          {p.salesCount}{" "}
                          {p.salesCount === 1 ? "Verkauf" : "Verkäufe"}
                        </div>
                      </div>
                      <span className="shrink-0 text-sm font-bold tabular-nums">
                        {formatCents(p.netCents)}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          ))}
      </div>
    </DashboardCard>
  )
}

/** Verlauf der letzten Aktivitäten mit Filter und Seitenwechsel. */
export function ActivityCard({
  dashboard,
  activityFilter,
  setActivityFilter,
  activityPage,
  setActivityPage,
}: {
  dashboard: FinanceDashboard
  activityFilter: string
  setActivityFilter: (filter: string) => void
  activityPage: number
  setActivityPage: React.Dispatch<React.SetStateAction<number>>
}) {
  // Verlauf / Aktivitäten (Filter & Paginierung 5 pro Seite)
  const filteredActivities = React.useMemo(() => {
    if (activityFilter === "all") return dashboard.activities
    return dashboard.activities.filter((a) => a.objectType === activityFilter)
  }, [dashboard.activities, activityFilter])

  const pageSize = 5
  const maxPage = Math.max(
    0,
    Math.ceil(filteredActivities.length / pageSize) - 1
  )
  const safePage = Math.min(activityPage, maxPage)
  const pagedActivities: DashboardActivity[] = filteredActivities.slice(
    safePage * pageSize,
    safePage * pageSize + pageSize
  )

  return (
    <DashboardCard
      title="Verlauf"
      footerStart={
        <Select
          value={activityFilter}
          onValueChange={(val) => {
            setActivityFilter(val || "all")
            setActivityPage(0)
          }}
        >
          <SelectTrigger
            aria-label="Verlauf filtern"
            size="sm"
            className={footerSelectClass}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">Alle Einträge</SelectItem>
            <SelectItem value="invoice">Rechnungen</SelectItem>
            <SelectItem value="expense">Belege</SelectItem>
            <SelectItem value="customer">Kunden</SelectItem>
            <SelectItem value="article">Produkte</SelectItem>
            <SelectItem value="bank_transaction">Bank</SelectItem>
          </SelectContent>
        </Select>
      }
      footerEnd={
        <>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={safePage <= 0}
            aria-label="Vorherige Seite"
            onClick={() => setActivityPage((p) => Math.max(0, p - 1))}
          >
            <ChevronLeftIcon className="size-4" />
          </Button>
          <span className="tabular-nums">
            {filteredActivities.length === 0
              ? "0 von 0"
              : `${safePage * pageSize + 1} – ${Math.min(
                  (safePage + 1) * pageSize,
                  filteredActivities.length
                )} von ${
                  activityFilter === "all"
                    ? Math.max(
                        dashboard.activitiesTotal,
                        filteredActivities.length
                      )
                    : filteredActivities.length
                }`}
          </span>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={safePage >= maxPage}
            aria-label="Nächste Seite"
            onClick={() => setActivityPage((p) => Math.min(maxPage, p + 1))}
          >
            <ChevronRightIcon className="size-4" />
          </Button>
        </>
      }
    >
      {pagedActivities.length === 0 ? (
        <DashboardEmpty>Keine Aktivitäten gefunden.</DashboardEmpty>
      ) : (
        <div className="space-y-4">
          {pagedActivities.map((act) => {
            const Icon = activityIcon(act.objectType)
            return (
              <div key={act.id} className="flex items-start gap-3">
                <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full border bg-muted/40 text-muted-foreground">
                  <Icon className="size-3.5" />
                </span>
                <div className="min-w-0">
                  <div className="text-xs font-medium tracking-wide text-muted-foreground">
                    {formatActivityDate(act.createdAt)}
                  </div>
                  <p className="mt-0.5 text-sm leading-snug">
                    <span className="font-semibold">{act.actorName}</span>{" "}
                    {act.summary}
                  </p>
                </div>
              </div>
            )
          })}
        </div>
      )}
    </DashboardCard>
  )
}
