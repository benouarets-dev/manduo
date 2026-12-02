import { PencilIcon, UsersIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { createCustomer, updateCustomer } from "./actions"
import { ContactRequests } from "@/components/customers/contact-requests"
import { CustomerDialog } from "@/components/customers/customer-dialog"
import { DataTable } from "@/components/data-table"
import { Pager } from "@/components/pager"
import { PageHeader } from "@/components/page-header"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { TabLinks } from "@/components/ui/tabs"
import { Badge } from "@/components/ui/badge"
import {
  api,
  type Customer,
  type CustomerPage,
  type Me,
  type NumberRange,
} from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { canWriteSales, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Kontakte" }

const views = [
  {
    id: "all",
    label: "Alle Kontakte",
    filter: "",
    type: "customer",
    createLabel: "Neuer Kontakt",
  },
  {
    id: "customers",
    label: "Kunden",
    filter: "customer,both",
    type: "customer",
    createLabel: "Neuer Kunde",
  },
  {
    id: "suppliers",
    label: "Lieferanten",
    filter: "supplier,both",
    type: "supplier",
    createLabel: "Neuer Lieferant",
  },
  {
    id: "leads",
    label: "Interessenten",
    filter: "lead",
    type: "lead",
    createLabel: "Neuer Interessent",
  },
] as const

const relationship: Record<Customer["customerType"], string> = {
  customer: "Kunde",
  supplier: "Lieferant",
  both: "Kunde & Lieferant",
  lead: "Interessent",
}

export default async function Page({ searchParams }: PageProps<"/customers">) {
  const params = await searchParams
  const view = views.find((item) => item.id === params.view) ?? views[0]
  const listQuery = new URLSearchParams(pageQuery(params, "customers"))
  if (view.filter) listQuery.set("customerType", view.filter)

  function viewHref(id: (typeof views)[number]["id"]) {
    const query = new URLSearchParams()
    for (const name of ["q", "kind", "archived"]) {
      const value = params[name]
      if (typeof value === "string" && value) query.set(name, value)
    }
    if (id !== "all") query.set("view", id)
    return query.size ? `/customers?${query}` : "/customers"
  }

  const [me, page, numberRangesRes] = await Promise.all([
    api<Me>("/v1/me"),
    api<CustomerPage>(`/v1/customers?${listQuery}`),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
  ])
  const suggestedCustomerNumber = me.managed
    ? undefined
    : numberRangesRes?.items.find((r) => r.kind === "customer")?.preview

  return (
    <>
      <PageHeader icon={UsersIcon} title="Kontakte">
        <CustomerDialog
          key={`${view.id}-${suggestedCustomerNumber ?? "new-customer"}`}
          action={createCustomer}
          defaultOpen={params.new === "1"}
          suggestedNumber={suggestedCustomerNumber}
          suggestedType={view.type}
          createLabel={view.createLabel}
        />
      </PageHeader>
      <TabLinks
        label="Kontaktansichten"
        items={views.map(({ id, label }) => ({
          href: viewHref(id),
          label,
          active: id === view.id,
        }))}
      />
      <ListView>
        <ListToolbar list="customers" />
        <DataTable
          columns={["Nummer", "Name", "Art", "Beziehung", "E-Mail", "Ort", ""]}
          empty="Keine Kontakte gefunden."
          rows={page.items.map((customer) => [
            customer.number || "–",
            <Link
              key="n"
              href={`/customers/${customer.id}`}
              className="font-medium text-kumo-link hover:underline"
            >
              {customer.displayName}
            </Link>,
            <Badge
              key="k"
              variant={
                customer.kind === "organization" ? "default" : "secondary"
              }
            >
              {customer.kind === "organization"
                ? "Organisation"
                : "Privatperson"}
            </Badge>,
            <Badge
              key="relationship"
              variant={
                customer.customerType === "customer" ? "outline" : "secondary"
              }
            >
              {relationship[customer.customerType]}
            </Badge>,
            customer.email || "–",
            customer.city || "–",
            <span key={customer.version} className="flex justify-end">
              {customer.archivedAt === null && !customer.managed && (
                <CustomerDialog
                  icon={<PencilIcon />}
                  action={updateCustomer.bind(
                    null,
                    customer.id,
                    customer.version
                  )}
                  customer={customer}
                />
              )}
            </span>,
          ])}
        />
        <Pager total={page.total} />
      </ListView>
      {view.id === "leads" && canWriteSales(me) && (
        <ContactRequests me={me} params={params} />
      )}
    </>
  )
}
