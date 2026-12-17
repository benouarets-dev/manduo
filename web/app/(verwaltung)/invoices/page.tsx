import { ListIcon } from "lucide-react"
import type { Metadata } from "next"

import { RecurringInvoicesView } from "@/components/billing/recurring-invoices-view"
import { InvoiceList } from "@/components/billing/invoice-list"
import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { ViewDef } from "@/components/database/types"
import {
  api,
  type ArticlePage,
  type Branding,
  type CustomerPage,
  type Invoice,
  type InvoicePage,
  type Me,
  type Members,
  type NumberRange,
  type QuotePage,
  type SignedAgreement,
  type TaxSettings,
} from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canBill, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Rechnungen" }

const invoiceViews: ViewDef[] = [
  {
    id: "default-overdue",
    name: "Überfällig",
    layout: "table",
    config: {
      filters: [{ field: "due", op: "is", value: "overdue" }],
      sorts: [{ field: "dueDate", dir: "asc" }],
    },
  },
  {
    id: "default-status",
    name: "Nach Status",
    layout: "board",
    config: { groupBy: "status" },
  },
  {
    id: "default-due",
    name: "Fälligkeiten",
    layout: "calendar",
    config: { dateField: "dueDate" },
  },
]

export default async function Page({ searchParams }: PageProps<"/invoices">) {
  const query = await searchParams
  if (query.view === "recurring") {
    return (
      <RecurringInvoicesView
        key={String(query.new === "1")}
        defaultOpen={query.new === "1"}
      />
    )
  }
  const editParam = typeof query.edit === "string" ? query.edit.trim() : ""
  const editId = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(
    editParam
  )
    ? editParam
    : ""
  const [
    page,
    me,
    customers,
    articles,
    quotes,
    members,
    taxSettings,
    branding,
    numberRanges,
    signedAgreementsRes,
    fetchedEditInvoice,
    db,
  ] = await Promise.all([
    api<InvoicePage>(`/v1/invoices?${pageQuery(query, "invoices")}`),
    api<Me>("/v1/me"),
    api<CustomerPage>("/v1/customers?limit=200"),
    optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
    optionalFeature(api<QuotePage>("/v1/quotes?limit=200")),
    optionalFeature(api<Members>("/v1/members?all=1")),
    optionalFeature(api<TaxSettings>("/v1/tax-settings")),
    optionalFeature(api<Branding>("/v1/branding")),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
    optionalFeature(api<{ items: SignedAgreement[] }>("/v1/signed-agreements")),
    editId
      ? optionalFeature(
          api<Invoice>(`/v1/invoices/${encodeURIComponent(editId)}`)
        )
      : Promise.resolve(null),
    loadDatabase("invoices"),
  ])
  const ranges = numberRanges?.items ?? []
  const nextInvoiceNumber =
    ranges.find((r) => r.kind === "invoice")?.preview ?? null
  const nextCreditNoteNumber =
    ranges.find((r) => r.kind === "credit_note")?.preview ?? null
  const initialEditInvoice = editId
    ? (fetchedEditInvoice ?? page.items.find((i) => i.id === editId) ?? null)
    : null
  return (
    <InvoiceList
      page={page}
      staff
      canCreate={!me.managed && canBill(me)}
      articles={articles?.items ?? []}
      quotes={quotes?.items ?? []}
      members={members?.items ?? []}
      taxSettings={taxSettings ?? null}
      branding={branding ?? null}
      ourRef={me.externalRef}
      nextInvoiceNumber={nextInvoiceNumber}
      nextCreditNoteNumber={nextCreditNoteNumber}
      signedAgreements={signedAgreementsRes?.items ?? []}
      initialEditInvoice={initialEditInvoice}
      database={(list) => (
        <ObjectDatabase
          object="invoices"
          records={db.records}
          total={db.total}
          properties={db.properties}
          defaults={invoiceViews}
          views={db.views}
          lead={{
            id: "list",
            name: "Liste",
            icon: <ListIcon />,
            content: list,
          }}
        />
      )}
      customers={customers.items
        .map(
          ({
            id,
            displayName,
            primaryContact,
            kind,
            street,
            postalCode,
            city,
            vatId,
          }) => ({
            id,
            name: displayName,
            primaryContact,
            kind,
            street,
            postalCode,
            city,
            vatId,
          })
        )
        .sort((a, b) => a.name.localeCompare(b.name, "de"))}
    />
  )
}
