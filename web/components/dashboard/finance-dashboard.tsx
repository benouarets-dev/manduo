"use client"

import {
  ArrowDownRightIcon,
  ArrowUpRightIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  FileTextIcon,
  LandmarkIcon,
  PackageIcon,
  PercentIcon,
  ReceiptIcon,
  ReceiptTextIcon,
  UserIcon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  XAxis,
  YAxis,
} from "recharts"

import {
  DashboardCard,
  DashboardCardLink,
  DashboardEmpty,
  DashboardStat,
} from "@/components/dashboard/dashboard-card"
import { ExpenseStudioDialog } from "@/components/billing/expense-studio-dialog"
import { InfoHint } from "@/components/info-hint"
import { Button } from "@/components/ui/button"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/components/ui/chart"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type {
  CostCenter,
  Customer,
  DashboardActivity,
  FinanceDashboard,
  Stats,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

const barChartConfig: ChartConfig = {
  beforeTax: { label: "Gewinn vor Steuern", color: "var(--chart-1)" },
  afterTax: {
    label: "Gewinn nach geschätzten Steuern",
    color: "var(--chart-2)",
  },
}

/** Tooltip-Zeile im Stil der übrigen Oberfläche: Farbe, Bezeichnung, Betrag in Euro. */
function euroTooltipRow(
  value: unknown,
  name: unknown,
  item: { color?: string; payload?: { color?: string; fill?: string } }
) {
  const key = String(name)
  const label =
    key in barChartConfig
      ? String(barChartConfig[key as keyof typeof barChartConfig].label)
      : key
  return (
    <div className="flex w-full items-center gap-2">
      <span
        className="size-2.5 shrink-0 rounded-[2px]"
        style={{
          backgroundColor:
            item.payload?.color ?? item.payload?.fill ?? item.color,
        }}
      />
      <span className="text-muted-foreground">{label}</span>
      <span className="ml-auto pl-3 font-mono font-medium text-foreground tabular-nums">
        {formatCents(Math.round(Number(value ?? 0) * 100))}
      </span>
    </div>
  )
}

const CUSTOMER_COLORS = ["#312e81", "#4338ca", "#6366f1", "#818cf8", "#a5b4fc"]
const EXPENSE_COLORS = ["#e11d48", "#f43f5e", "#fb7185", "#fda4af", "#fecdd3"]

/** Zeitraum- und Filterauswahl in der Fußzeile jeder Karte. */
const footerSelectClass = "min-w-40"

function formatAxisEuro(euros: number): string {
  const abs = Math.abs(euros)
  const sign = euros < 0 ? "−" : ""
  if (abs >= 1_000_000) {
    return `${sign}${(abs / 1_000_000).toFixed(1).replace(".", ",")} Mio €`
  }
  if (abs >= 1_000) {
    const k = abs / 1_000
    return `${sign}${Number.isInteger(k) ? k : k.toFixed(1).replace(".", ",")}k €`
  }
  return `${sign}${Math.round(abs)} €`
}

function formatActivityDate(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const day = d.getDate()
  const month = d.toLocaleDateString("de-DE", { month: "long" }).toUpperCase()
  const year = d.getFullYear()
  const time = d.toLocaleTimeString("de-DE", {
    hour: "2-digit",
    minute: "2-digit",
  })
  return `${day}. ${month} ${year} · ${time}`
}

function activityIcon(objectType: string) {
  switch (objectType) {
    case "customer":
    case "contact":
      return UserIcon
    case "invoice":
    case "quote":
    case "recurring_invoice":
      return FileTextIcon
    case "article":
    case "warehouse":
      return PackageIcon
    case "expense":
      return ReceiptIcon
    case "bank_transaction":
    case "payment_account":
      return LandmarkIcon
    default:
      return FileTextIcon
  }
}

/** Halbkreis-Gauge für den Buchhaltungsscore (0–100 %) – reine SVG ohne CSP-inline-Styles. */
function AccountingScoreGauge({ score }: { score: number }) {
  const clamped = Math.max(0, Math.min(100, score))
  const r = 74
  const cx = 100
  const cy = 92
  const circumference = Math.PI * r
  const filled = (clamped / 100) * circumference
  const angleRad = Math.PI - (clamped / 100) * Math.PI
  const needleX = cx + (r - 14) * Math.cos(angleRad)
  const needleY = cy - (r - 14) * Math.sin(angleRad)
  const strokeColor =
    clamped >= 100 ? "#10b981" : clamped >= 85 ? "#f59e0b" : "#1e1b4b"

  return (
    <div className="flex flex-col items-center">
      <svg
        viewBox="0 0 200 112"
        className="h-36 w-full max-w-[230px]"
        aria-label={`Buchhaltungsscore ${clamped} Prozent`}
      >
        {/* Hintergrund-Halbkreis */}
        <path
          d={`M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}`}
          fill="none"
          stroke="currentColor"
          className="text-muted/70"
          strokeWidth="18"
          strokeLinecap="butt"
        />
        {/* Fortschritts-Halbkreis */}
        <path
          d={`M ${cx - r} ${cy} A ${r} ${r} 0 0 1 ${cx + r} ${cy}`}
          fill="none"
          stroke={strokeColor}
          strokeWidth="18"
          strokeDasharray={`${filled} ${circumference}`}
          strokeLinecap="butt"
        />
        {/* Indikator-Punkt */}
        <circle cx={needleX} cy={needleY} r="4" fill={strokeColor} />
        <text
          x={cx}
          y={cy - 4}
          textAnchor="middle"
          className="fill-foreground text-[28px] font-bold"
        >
          {clamped}%
        </text>
      </svg>
      <div className="mt-1 flex items-center gap-4 text-[11px] text-muted-foreground">
        <span className="flex items-center gap-1">
          <span className="size-2 rounded-full bg-rose-500" />0 – 85
        </span>
        <span className="flex items-center gap-1">
          <span className="size-2 rounded-full bg-amber-500" />
          85 – 99
        </span>
        <span className="flex items-center gap-1">
          <span className="size-2 rounded-full bg-emerald-500" />
          100
        </span>
      </div>
    </div>
  )
}

export function FinanceDashboardView({
  dashboard,
  costCenters,
  recentCustomers,
  canBill,
  managed,
  chartOfAccounts = "SKR04",
  defaultPriceInputMode = "gross",
}: {
  dashboard: FinanceDashboard
  stats: Stats
  costCenters: CostCenter[]
  recentCustomers: Customer[]
  canBill: boolean
  managed: boolean
  chartOfAccounts?: "SKR04" | "SKR03"
  defaultPriceInputMode?: "net" | "gross"
}) {
  const router = useRouter()
  const [basis, setBasis] = React.useState<"net" | "gross">("net")
  const [studioOpen, setStudioOpen] = React.useState(false)
  const [selectedAccountId, setSelectedAccountId] = React.useState("all")
  const [activityFilter, setActivityFilter] = React.useState("all")
  const [activityPage, setActivityPage] = React.useState(0)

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

  function navigateParams(next: {
    year?: number
    period?: string
    widgetRange?: string
  }) {
    const params = new URLSearchParams()
    const y = next.year ?? dashboard.year
    const p = next.period ?? dashboard.period
    const w = next.widgetRange ?? dashboard.widgetRange
    params.set("year", String(y))
    params.set("period", p)
    params.set("widgetRange", w)
    router.push(`/overview?${params.toString()}`)
  }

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

  // Bank-Filter
  const filteredTransactions = React.useMemo(() => {
    const list =
      selectedAccountId === "all"
        ? dashboard.recentTransactions
        : dashboard.recentTransactions.filter(
            (t) => t.paymentAccountId === selectedAccountId
          )
    return list.slice(0, 4)
  }, [dashboard.recentTransactions, selectedAccountId])

  const displayedBankBalance = React.useMemo(() => {
    if (selectedAccountId === "all") return dashboard.bankTotalBalanceCents
    return (
      dashboard.bankAccounts.find((a) => a.id === selectedAccountId)
        ?.balanceCents ?? 0
    )
  }, [
    dashboard.bankAccounts,
    dashboard.bankTotalBalanceCents,
    selectedAccountId,
  ])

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

  // Kleinunternehmergrenze (§ 19 UStG)
  const sb = dashboard.smallBusinessStatus
  const sbLimitCents = sb.currentYearLimitCents || 10_000_000
  const sbReferenceLimitCents =
    sb.priorYearLimitCents > 0 &&
    sb.currentYearNetCents <= sb.priorYearLimitCents
      ? sb.priorYearLimitCents
      : sbLimitCents
  const sbPct = Math.min(
    100,
    sbReferenceLimitCents > 0
      ? Math.round((sb.currentYearNetCents / sbReferenceLimitCents) * 100)
      : 0
  )

  const vendorSuggestions = React.useMemo(
    () =>
      recentCustomers.map((c) => c.name).filter((n): n is string => Boolean(n)),
    [recentCustomers]
  )

  const widgetRangeSelect = (
    <Select
      value={dashboard.widgetRange}
      onValueChange={(val) => {
        if (val) navigateParams({ widgetRange: val })
      }}
    >
      <SelectTrigger size="sm" className={footerSelectClass}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="3m">Letzte 3 Monate</SelectItem>
        <SelectItem value="year">Geschäftsjahr {dashboard.year}</SelectItem>
      </SelectContent>
    </Select>
  )

  return (
    <div className="flex flex-col gap-5">
      {/* 1. Schnellaktionen (wie sevDesk oben) */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Link
          href="/invoices?new=1"
          className="group flex flex-col justify-between gap-3 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40 hover:bg-muted/30"
        >
          <ReceiptTextIcon className="size-5 text-muted-foreground transition-colors group-hover:text-foreground" />
          <span className="text-sm font-semibold">Rechnung schreiben</span>
        </Link>

        {canBill ? (
          <button
            type="button"
            onClick={() => setStudioOpen(true)}
            className="group flex flex-col justify-between gap-3 rounded-xl border bg-card p-4 text-left transition-colors hover:border-primary/40 hover:bg-muted/30"
          >
            <ReceiptIcon className="size-5 text-muted-foreground transition-colors group-hover:text-foreground" />
            <span className="text-sm font-semibold">Ausgabe hochladen</span>
          </button>
        ) : (
          <Link
            href="/expenses"
            className="group flex flex-col justify-between gap-3 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40 hover:bg-muted/30"
          >
            <ReceiptIcon className="size-5 text-muted-foreground transition-colors group-hover:text-foreground" />
            <span className="text-sm font-semibold">Belege ansehen</span>
          </Link>
        )}

        <Link
          href="/payments?assignment=open"
          className="group flex flex-col justify-between gap-3 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40 hover:bg-muted/30"
        >
          <LandmarkIcon className="size-5 text-muted-foreground transition-colors group-hover:text-foreground" />
          <span className="text-sm font-semibold">Zahlungen zuordnen</span>
        </Link>

        <Link
          href={
            managed ? "/invoices" : `/invoices/datev?chart=${chartOfAccounts}`
          }
          className="group flex flex-col justify-between gap-3 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40 hover:bg-muted/30"
        >
          <PercentIcon className="size-5 text-muted-foreground transition-colors group-hover:text-foreground" />
          <span className="text-sm font-semibold">UStVA &amp; DATEV</span>
        </Link>
      </div>

      {/* 2. Gewinn vor Steuern (Hauptkarte) */}
      <section className="rounded-2xl border bg-card">
        <div className="flex flex-wrap items-start justify-between gap-4 p-5 pb-3">
          <div className="flex flex-wrap gap-x-8 gap-y-3">
            <div>
              <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
                <span>Gewinn vor Steuern</span>
                <InfoHint
                  title="Gewinn vor Steuern (EÜR)"
                  content="Einnahmen aus ausgestellten Rechnungen (inkl. sonstiger Beleg-Einnahmen) abzüglich erfasster Ausgaben und Wareneinsatz im gewählten Zeitraum."
                />
              </div>
              <div className="mt-1 text-3xl font-bold tracking-tight tabular-nums">
                {formatCents(profitCents)}
              </div>
            </div>
            <div>
              <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
                <span>Gewinn nach geschätzten Steuern</span>
                <InfoHint
                  title="Geschätzte Steuern"
                  content={`Manduo berechnet ${taxRate} auf den positiven Nettogewinn des gewählten Zeitraums. Im Diagramm gilt der jeweilige Monat. Der Abzug ist in der Netto- und Bruttoansicht gleich.`}
                />
              </div>
              <div className="mt-1 text-3xl font-bold tracking-tight tabular-nums">
                {formatCents(profitCents - dashboard.estimatedProfitTaxCents)}
              </div>
            </div>
            <div>
              <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
                <span>Steuerabzug ({taxRate})</span>
              </div>
              <div className="mt-1 text-3xl font-bold tracking-tight text-muted-foreground tabular-nums">
                {formatCents(dashboard.estimatedProfitTaxCents)}
              </div>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <div className="rounded-xl bg-muted/50 px-4 py-2.5">
              <div className="flex items-center justify-end gap-1.5 text-xs text-muted-foreground">
                <span>Einnahmen</span>
              </div>
              <div className="mt-0.5 text-right text-lg font-bold tabular-nums">
                {formatCents(revenueCents)}
              </div>
            </div>

            <div className="rounded-xl bg-muted/50 px-4 py-2.5">
              <div className="flex items-center justify-end gap-1.5 text-xs text-muted-foreground">
                <span>Ausgaben</span>
              </div>
              <div className="mt-0.5 text-right text-lg font-bold tabular-nums">
                {formatCents(expensesCents)}
              </div>
            </div>
          </div>
        </div>

        <div className="px-4 pb-2">
          <ChartContainer config={barChartConfig} className="h-[250px] w-full">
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
              <span className="size-2.5 rounded-sm bg-(--chart-1)" /> Vor
              Steuern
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
            <SelectTrigger size="sm" className={footerSelectClass}>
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

      {/* 3. Ausstehende Rechnungen & Kleinunternehmergrenze / USt */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {/* Ausstehende Rechnungen */}
        <DashboardCard
          title="Ausstehende Rechnungen"
          footerEnd={
            <DashboardCardLink href="/invoices">
              Zahlungserinnerung senden
            </DashboardCardLink>
          }
        >
          <DashboardStat
            label="Ausstehender Betrag"
            value={formatCents(dashboard.openGrossCents)}
          />

          <div className="mt-3 divide-y">
            {(
              [
                [
                  "Fällig",
                  dashboard.overdueCount,
                  dashboard.overdueGrossCents,
                  "bg-rose-500/15 text-rose-700 dark:text-rose-300",
                ],
                [
                  "Offen",
                  dashboard.openOnlyCount,
                  dashboard.openOnlyGrossCents,
                  "bg-amber-500/20 text-amber-800 dark:text-amber-300",
                ],
                [
                  "Teilbezahlt",
                  dashboard.partialCount,
                  dashboard.partialGrossCents,
                  "bg-muted text-muted-foreground",
                ],
              ] as const
            ).map(([label, count, cents, tone]) => (
              <Link
                key={label}
                href="/invoices"
                className="flex items-center justify-between py-3 text-sm transition-colors hover:text-primary"
              >
                <span className="flex items-center gap-2.5">
                  <span
                    className={`inline-flex min-w-7 items-center justify-center rounded-full px-2 py-0.5 text-xs font-semibold tabular-nums ${tone}`}
                  >
                    {count}
                  </span>
                  <span>{label}</span>
                </span>
                <span className="flex items-center gap-2 font-semibold tabular-nums">
                  {formatCents(cents)}
                  <ChevronRightIcon className="size-4 text-muted-foreground" />
                </span>
              </Link>
            ))}
          </div>
        </DashboardCard>

        {/* Kleinunternehmergrenze oder USt-Übersicht */}
        <DashboardCard
          title={
            dashboard.taxRegime === "small_business"
              ? "Kleinunternehmergrenze"
              : `Umsatz & USt ${dashboard.year}`
          }
          info={
            dashboard.taxRegime === "small_business"
              ? {
                  title: "Kleinunternehmerregelung (§ 19 UStG)",
                  content:
                    "Die Kleinunternehmerregelung gilt ab 2025, wenn der Vorjahresumsatz höchstens 25.000 € betrug und im laufenden Jahr 100.000 € nicht überschreitet.",
                }
              : {
                  title: "Umsatzsteuer-Zahllast",
                  content:
                    "Vereinnahmte Umsatzsteuer aus Ausgangsrechnungen abzüglich abziehbarer Vorsteuer aus erfassten Eingangsbelegen.",
                }
          }
          footerEnd={
            <DashboardCardLink href="/invoices?new=1">
              Rechnung schreiben
            </DashboardCardLink>
          }
        >
          {dashboard.taxRegime === "small_business" ? (
            <>
              <DashboardStat
                label={`Umsatz ${sb.year}`}
                value={formatCents(sb.currentYearNetCents)}
              />

              <div className="mt-4">
                <div className="h-9 w-full overflow-hidden rounded-lg bg-indigo-500/20">
                  <div
                    className="h-full rounded-lg bg-indigo-700 transition-all"
                    style={{ width: `${Math.max(sbPct, 3)}%` }}
                  />
                </div>
                <div className="mt-2 flex items-start justify-between text-xs">
                  <span className="font-medium">
                    Umsatz {sb.year} ({sbPct} %)
                  </span>
                  <div className="text-right">
                    <div className="font-medium">Umsatzsteuerpflicht</div>
                    <div className="text-muted-foreground tabular-nums">
                      {formatCents(sbReferenceLimitCents)}
                    </div>
                  </div>
                </div>
              </div>
            </>
          ) : (
            <>
              <DashboardStat
                label={
                  dashboard.vatBalanceCents >= 0
                    ? "USt-Zahllast"
                    : "Vorsteuer-Überhang"
                }
                value={formatCents(Math.abs(dashboard.vatBalanceCents))}
              />

              <div className="mt-4 space-y-2 text-sm">
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">
                    Umsatzsteuer (Ausgang)
                  </span>
                  <span className="font-semibold tabular-nums">
                    {formatCents(dashboard.revenueTaxCents)}
                  </span>
                </div>
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">
                    Vorsteuer (Belege)
                  </span>
                  <span className="font-semibold tabular-nums">
                    − {formatCents(dashboard.directExpensesTaxCents)}
                  </span>
                </div>
                <div className="flex items-center justify-between border-t pt-2">
                  <span className="text-muted-foreground">
                    Bezahlte Rechnungen (Brutto)
                  </span>
                  <span className="font-semibold tabular-nums">
                    {formatCents(dashboard.paidGrossCents)}
                  </span>
                </div>
              </div>
            </>
          )}
        </DashboardCard>
      </div>

      {/* 4. Bank & Buchhaltungsscore */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {/* Bank */}
        <DashboardCard
          title="Bank"
          footerEnd={
            <DashboardCardLink href="/payments">
              Alle Zahlungen anzeigen
            </DashboardCardLink>
          }
        >
          <DashboardStat
            label="Gesamtsaldo"
            value={formatCents(displayedBankBalance)}
            aside={
              <div className="flex items-center -space-x-1.5">
                {dashboard.bankAccounts.slice(0, 2).map((acc) => (
                  <span
                    key={acc.id}
                    title={acc.name}
                    className="flex size-7 items-center justify-center rounded-full border bg-background text-rose-600"
                  >
                    <LandmarkIcon className="size-3.5" />
                  </span>
                ))}
                {dashboard.bankAccounts.length > 2 && (
                  <span className="flex size-7 items-center justify-center rounded-full border bg-indigo-600 text-[11px] font-semibold text-white">
                    +{dashboard.bankAccounts.length - 2}
                  </span>
                )}
              </div>
            }
          >
            <div className="mt-3">
              <Select
                value={selectedAccountId}
                onValueChange={(v) => setSelectedAccountId(v || "all")}
              >
                <SelectTrigger className="h-9 w-full bg-background/80">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">Alle Konten</SelectItem>
                  {dashboard.bankAccounts.map((acc) => (
                    <SelectItem key={acc.id} value={acc.id}>
                      {acc.name} ({formatCents(acc.balanceCents)})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </DashboardStat>

          {filteredTransactions.length === 0 ? (
            <DashboardEmpty>
              Noch keine Bank-Transaktionen erfasst.
            </DashboardEmpty>
          ) : (
            <div className="mt-3 divide-y">
              {filteredTransactions.map((tx) => {
                const positive = tx.amountCents > 0
                return (
                  <div
                    key={tx.id}
                    className="flex items-center justify-between gap-3 py-2.5"
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      <span className="flex size-8 shrink-0 items-center justify-center rounded-full border bg-muted/40 text-rose-600">
                        <LandmarkIcon className="size-3.5" />
                      </span>
                      <div className="min-w-0">
                        <div className="truncate text-sm font-medium">
                          {tx.counterparty}
                        </div>
                        <div className="truncate text-xs text-muted-foreground">
                          {formatDate(tx.bookingDate)}
                          {tx.purpose ? ` · ${tx.purpose}` : ""}
                        </div>
                      </div>
                    </div>
                    <span
                      className={`shrink-0 text-sm font-semibold tabular-nums ${
                        positive
                          ? "rounded-md bg-emerald-500/15 px-2 py-0.5 text-emerald-700 dark:text-emerald-300"
                          : ""
                      }`}
                    >
                      {formatCents(tx.amountCents)}
                    </span>
                  </div>
                )
              })}
            </div>
          )}
        </DashboardCard>

        {/* Buchhaltungsscore */}
        <DashboardCard
          title="Buchhaltungsscore"
          info={{
            title: "Buchhaltungsscore",
            content:
              "Zeigt den Anteil aller Bank-Zahlungen, die bereits einer Rechnung oder einem Beleg zugeordnet sind. 100 % bedeutet, dass alle Zahlungen verbucht sind.",
          }}
          footerStart={widgetRangeSelect}
          footerEnd={
            <span className="tabular-nums">
              {dashboard.totalTransactionsCount} Buchungen gesamt
            </span>
          }
        >
          <div className="mb-4">
            <AccountingScoreGauge score={dashboard.accountingScorePercent} />
          </div>

          <DashboardStat
            label="Zahlungen ohne Beleg"
            value={dashboard.unmatchedTransactionsCount}
            aside={
              <Button
                size="sm"
                className="self-center"
                nativeButton={false}
                render={<Link href="/payments?assignment=open" />}
              >
                Score verbessern
              </Button>
            }
          />
        </DashboardCard>
      </div>

      {/* 5. Top 5 Kunden & Top 5 Ausgaben */}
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
              <DashboardCardLink href={card.href}>
                {card.link}
              </DashboardCardLink>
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

      {/* 6. Produkte & Dienstleistungen + Verlauf */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {/* Produkte & Dienstleistungen */}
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
                <div key={label} className="rounded-xl bg-muted/50 p-4">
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

        {/* Verlauf */}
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
              <SelectTrigger size="sm" className={footerSelectClass}>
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
                      <div className="text-[11px] font-medium tracking-wide text-muted-foreground">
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
      </div>

      {/* Beleg-Scan & Neue Ausgabe Studio */}
      {canBill && (
        <ExpenseStudioDialog
          open={studioOpen}
          onOpenChange={setStudioOpen}
          costCenters={costCenters}
          paymentAccounts={dashboard.bankAccounts}
          vendorSuggestions={vendorSuggestions}
          chartOfAccounts={chartOfAccounts}
          defaultPriceInputMode={defaultPriceInputMode}
          onSaved={() => router.refresh()}
        />
      )}
    </div>
  )
}
