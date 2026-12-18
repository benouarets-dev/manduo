"use client"

import { useRouter } from "next/navigation"
import * as React from "react"

import {
  ActivityCard,
  ProductsCard,
  TopSharesRow,
} from "@/components/dashboard/finance-detail-cards"
import { footerSelectClass } from "@/components/dashboard/finance-dashboard-helpers"
import {
  AccountingScoreCard,
  BankCard,
  OpenInvoicesCard,
  TaxStatusCard,
} from "@/components/dashboard/finance-overview-cards"
import { ProfitSection } from "@/components/dashboard/finance-profit-section"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { FinanceDashboard } from "@/lib/api"

export function FinanceDashboardView({
  todo,
  dashboard,
}: {
  /** Liste „Zu erledigen“, steht neben dem Gewinnverlauf. */
  todo?: React.ReactNode
  dashboard: FinanceDashboard
}) {
  const router = useRouter()
  const [basis, setBasis] = React.useState<"net" | "gross">("net")
  const [selectedAccountId, setSelectedAccountId] = React.useState("all")
  const [activityFilter, setActivityFilter] = React.useState("all")
  const [activityPage, setActivityPage] = React.useState(0)

  const isNet = basis === "net"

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

  const widgetRangeSelect = (
    <Select
      value={dashboard.widgetRange}
      onValueChange={(val) => {
        if (val) navigateParams({ widgetRange: val })
      }}
    >
      <SelectTrigger
        aria-label="Zeitraum"
        size="sm"
        className={footerSelectClass}
      >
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
      {/* 2. Zu erledigen und Gewinnverlauf */}
      <div className="grid grid-cols-1 items-start gap-5 lg:grid-cols-5">
        {todo && <div className="flex flex-col lg:col-span-2">{todo}</div>}
        <ProfitSection
          dashboard={dashboard}
          todo={!!todo}
          basis={basis}
          setBasis={setBasis}
          navigateParams={navigateParams}
        />
      </div>

      {/* 3. Ausstehende Rechnungen & Kleinunternehmergrenze / USt */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {/* Ausstehende Rechnungen */}
        <OpenInvoicesCard dashboard={dashboard} />

        {/* Kleinunternehmergrenze oder USt-Übersicht */}
        <TaxStatusCard dashboard={dashboard} />
      </div>

      {/* 4. Bank & Buchhaltungsscore */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {/* Bank */}
        <BankCard
          dashboard={dashboard}
          selectedAccountId={selectedAccountId}
          setSelectedAccountId={setSelectedAccountId}
        />

        {/* Buchhaltungsscore */}
        <AccountingScoreCard
          dashboard={dashboard}
          widgetRangeSelect={widgetRangeSelect}
        />
      </div>

      {/* 5. Top 5 Kunden & Top 5 Ausgaben */}
      <TopSharesRow
        dashboard={dashboard}
        isNet={isNet}
        widgetRangeSelect={widgetRangeSelect}
      />

      {/* 6. Produkte & Dienstleistungen + Verlauf */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {/* Produkte & Dienstleistungen */}
        <ProductsCard
          dashboard={dashboard}
          widgetRangeSelect={widgetRangeSelect}
        />

        {/* Verlauf */}
        <ActivityCard
          dashboard={dashboard}
          activityFilter={activityFilter}
          setActivityFilter={setActivityFilter}
          activityPage={activityPage}
          setActivityPage={setActivityPage}
        />
      </div>
    </div>
  )
}
