import type { Metadata } from "next"

import { ExpensesClient } from "@/components/billing/expenses-client"
import {
  api,
  type CostCenter,
  type CustomerPage,
  type Expense,
  type Me,
  type PaymentAccount,
  type TaxSettings,
} from "@/lib/api"
import { canBill, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Ausgaben" }

export default async function Page() {
  const [me, recent, open, costCenters, accounts, customers, tax] =
    await Promise.all([
      api<Me>("/v1/me"),
      api<{ items: Expense[] }>("/v1/expenses?limit=200"),
      // Alle offenen Zahlungen, auch ältere als die letzten 200 Belege.
      optionalFeature(
        api<{ items: Expense[] }>("/v1/expenses?status=open&limit=200")
      ),
      optionalFeature(api<{ items: CostCenter[] }>("/v1/cost-centers")),
      optionalFeature(api<{ items: PaymentAccount[] }>("/v1/payment-accounts")),
      optionalFeature(api<CustomerPage>("/v1/customers?limit=100")),
      optionalFeature(api<TaxSettings>("/v1/tax-settings")),
    ])

  const known = new Set(recent.items.map((e) => e.id))
  const expenses = {
    items: [
      ...recent.items,
      ...(open?.items.filter((e) => !known.has(e.id)) ?? []),
    ],
  }

  const vendorSuggestions = Array.from(
    new Set(
      [
        ...(customers?.items.map((c) => c.name) ?? []),
        ...expenses.items.map((e) => e.vendor),
      ].filter((v): v is string => Boolean(v))
    )
  )

  const chartOfAccounts =
    tax?.profile?.chartOfAccounts === "SKR03" ? "SKR03" : "SKR04"
  const priceInputMode =
    tax?.profile?.priceInputMode === "net" ? "net" : "gross"

  return (
    <ExpensesClient
      expenses={expenses.items}
      costCenters={costCenters?.items ?? []}
      paymentAccounts={accounts?.items ?? []}
      vendorSuggestions={vendorSuggestions}
      canBill={canBill(me)}
      chartOfAccounts={chartOfAccounts}
      defaultPriceInputMode={priceInputMode}
    />
  )
}
