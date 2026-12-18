"use client"

import { ChevronRightIcon, LandmarkIcon } from "lucide-react"
import Link from "next/link"
import * as React from "react"

import {
  DashboardCard,
  DashboardCardLink,
  DashboardEmpty,
  DashboardStat,
} from "@/components/dashboard/dashboard-card"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { FinanceDashboard } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

/** Ausstehende Rechnungen nach Fällig, Offen und Teilbezahlt. */
export function OpenInvoicesCard({
  dashboard,
}: {
  dashboard: FinanceDashboard
}) {
  return (
    <DashboardCard
      title="Ausstehende Rechnungen"
      footerEnd={
        <DashboardCardLink href="/invoices">
          Zahlungserinnerung senden
        </DashboardCardLink>
      }
    >
      <div className="divide-y">
        {(
          [
            [
              "Fällig",
              dashboard.overdueCount,
              dashboard.overdueGrossCents,
              "bg-destructive/15 text-destructive dark:text-destructive",
            ],
            [
              "Offen",
              dashboard.openOnlyCount,
              dashboard.openOnlyGrossCents,
              "bg-muted text-foreground dark:text-muted-foreground",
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
  )
}

/** Kleinunternehmergrenze oder USt-Übersicht, je nach Steuerregelung. */
export function TaxStatusCard({ dashboard }: { dashboard: FinanceDashboard }) {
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

  return (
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
            <div className="h-2.5 w-full overflow-hidden rounded-full bg-muted">
              <div
                className="h-full rounded-full bg-primary transition-all"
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
              <span className="text-muted-foreground">Vorsteuer (Belege)</span>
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
  )
}

/** Bank: Gesamtsaldo, Kontofilter und letzte Transaktionen. */
export function BankCard({
  dashboard,
  selectedAccountId,
  setSelectedAccountId,
}: {
  dashboard: FinanceDashboard
  selectedAccountId: string
  setSelectedAccountId: (id: string) => void
}) {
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

  return (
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
                role="img"
                aria-label={`Bankkonto ${acc.name}`}
                className="flex size-7 items-center justify-center rounded-full border bg-background text-muted-foreground"
              >
                <LandmarkIcon aria-hidden className="size-3.5" />
              </span>
            ))}
            {dashboard.bankAccounts.length > 2 && (
              <span className="flex size-7 items-center justify-center rounded-full border bg-muted text-xs font-semibold text-foreground">
                +{dashboard.bankAccounts.length - 2}
                <span className="sr-only"> weitere Bankkonten</span>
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
            <SelectTrigger
              aria-label="Konto"
              className="h-9 w-full bg-background/80"
            >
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
        <DashboardEmpty>Noch keine Bank-Transaktionen erfasst.</DashboardEmpty>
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
                  <span className="flex size-8 shrink-0 items-center justify-center rounded-full border bg-muted/40 text-muted-foreground">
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
                      ? "rounded-md bg-muted px-2 py-0.5 text-foreground dark:text-muted-foreground"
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
  )
}

/** Buchhaltungsscore: Anteil der Zahlungen mit Beleg. */
export function AccountingScoreCard({
  dashboard,
  widgetRangeSelect,
}: {
  dashboard: FinanceDashboard
  widgetRangeSelect: React.ReactNode
}) {
  return (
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
      {dashboard.totalTransactionsCount === 0 ? (
        <DashboardEmpty>
          Noch keine Buchungen. Sobald Bankumsätze da sind, steht hier, wie
          viele schon einem Beleg zugeordnet sind.
        </DashboardEmpty>
      ) : (
        <div className="flex flex-1 flex-col justify-between gap-4">
          <DashboardStat
            label="Zugeordnet"
            value={`${dashboard.accountingScorePercent} %`}
          >
            <p className="mt-1 text-xs text-muted-foreground">
              {dashboard.totalTransactionsCount -
                dashboard.unmatchedTransactionsCount}{" "}
              von {dashboard.totalTransactionsCount} Zahlungen haben einen
              Beleg.
            </p>
          </DashboardStat>
          {dashboard.unmatchedTransactionsCount > 0 && (
            <div className="flex items-center justify-between gap-3 border-t pt-3 text-sm">
              <span>
                <span className="font-medium tabular-nums">
                  {dashboard.unmatchedTransactionsCount}
                </span>{" "}
                Zahlungen ohne Beleg
              </span>
              <Button
                size="sm"
                variant="outline"
                nativeButton={false}
                render={<Link href="/payments?assignment=open" />}
              >
                Zuordnen
              </Button>
            </div>
          )}
        </div>
      )}
    </DashboardCard>
  )
}
