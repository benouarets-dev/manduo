import { RecurringInvoicesClient } from "@/components/billing/recurring-invoices-client"
import {
  api,
  type ArticlePage,
  type CustomerPage,
  type Me,
  type RecurringInvoice,
  type TaxSettings,
} from "@/lib/api"
import { canBill, optionalFeature } from "@/lib/roles"

export async function RecurringInvoicesView({
  defaultOpen,
}: {
  defaultOpen: boolean
}) {
  const [me, recurring, customers, articles, tax] = await Promise.all([
    api<Me>("/v1/me"),
    api<{ items: RecurringInvoice[] }>("/v1/recurring-invoices"),
    api<CustomerPage>("/v1/customers?limit=200"),
    optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
    optionalFeature(api<TaxSettings>("/v1/tax-settings")),
  ])

  return (
    <RecurringInvoicesClient
      defaultOpen={defaultOpen}
      items={recurring.items}
      customers={customers.items}
      articles={articles?.items ?? []}
      canBill={!me.managed && canBill(me)}
      defaultTaxRegime={tax?.taxRegime ?? "standard"}
      defaultTaxRate={tax?.defaultVatRate ?? 1900}
    />
  )
}
