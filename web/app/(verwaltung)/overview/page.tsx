import { LayoutDashboardIcon } from "lucide-react"
import type { Metadata } from "next"

import { FinanceDashboardView } from "@/components/dashboard/finance-dashboard"
import type { OnboardingState } from "@/components/onboarding-actions"
import { OnboardingButton } from "@/components/onboarding-card"
import { PageHeader } from "@/components/page-header"
import {
  api,
  type CostCenter,
  type CustomerPage,
  type FinanceDashboard,
  type Me,
  type Stats,
  type TaxSettings,
} from "@/lib/api"
import { canBill, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Übersicht" }

export default async function Page({ searchParams }: PageProps<"/overview">) {
  const query = await searchParams
  const params = new URLSearchParams()
  const rawYear = typeof query.year === "string" ? query.year.trim() : ""
  if (/^\d{4}$/.test(rawYear)) params.set("year", rawYear)
  const rawPeriod = typeof query.period === "string" ? query.period.trim() : ""
  params.set("period", rawPeriod === "year" ? "year" : "12m")
  const rawRange =
    typeof query.widgetRange === "string" ? query.widgetRange.trim() : ""
  params.set("widgetRange", rawRange === "year" ? "year" : "3m")

  const [me, stats, recent, onboarding, finance, costCenters, tax] =
    await Promise.all([
      api<Me>("/v1/me"),
      api<Stats>("/v1/stats"),
      api<CustomerPage>("/v1/customers?limit=50"),
      api<OnboardingState>("/v1/onboarding"),
      optionalFeature(
        api<FinanceDashboard>(`/v1/dashboard/finance?${params.toString()}`)
      ),
      optionalFeature(api<{ items: CostCenter[] }>("/v1/cost-centers")),
      optionalFeature(api<TaxSettings>("/v1/tax-settings")),
    ])

  const chartOfAccounts =
    tax?.profile?.chartOfAccounts === "SKR03" ? "SKR03" : "SKR04"
  const priceInputMode =
    tax?.profile?.priceInputMode === "net" ? "net" : "gross"

  return (
    <>
      <PageHeader icon={LayoutDashboardIcon} title={me.tenant}>
        <OnboardingButton
          state={onboarding}
          canDismiss={me.role === "owner" || me.role === "admin"}
        />
      </PageHeader>
      <div className="flex flex-col gap-6">
        {finance && (
          <FinanceDashboardView
            dashboard={finance}
            stats={stats}
            costCenters={costCenters?.items ?? []}
            recentCustomers={recent.items}
            canBill={canBill(me)}
            managed={me.managed}
            chartOfAccounts={chartOfAccounts}
            defaultPriceInputMode={priceInputMode}
          />
        )}
      </div>
    </>
  )
}
