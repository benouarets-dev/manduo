import { FileTextIcon, ListIcon } from "lucide-react"
import type { Metadata } from "next"

import { ExternalQuotes } from "@/components/billing/external-quotes"
import { loadDatabase } from "@/components/database/load"
import { ObjectDatabase } from "@/components/database/object-database"
import type { ViewDef } from "@/components/database/types"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { createQuote } from "@/components/sales/actions"
import { QuoteDialog } from "@/components/sales/quote-dialog"
import { QuoteTable } from "@/components/sales/quote-table"
import {
  api,
  type ArticlePage,
  type Branding,
  type CustomerPage,
  type ExternalQuotePage,
  type Me,
  type Members,
  type NumberRange,
  type QuotePage,
  type TaxSettings,
  type TextTemplate,
} from "@/lib/api"
import { defaultValidUntil } from "@/lib/dates"
import { pageQuery } from "@/lib/paging"
import { canWriteSales, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Angebote" }

const quoteViews: ViewDef[] = [
  {
    id: "default-status",
    name: "Nach Status",
    layout: "board",
    config: { groupBy: "status" },
  },
  {
    id: "default-valid",
    name: "Gültigkeit",
    layout: "calendar",
    config: { dateField: "validUntil" },
  },
]

export default async function Page({ searchParams }: PageProps<"/quotes">) {
  const [me, params] = await Promise.all([api<Me>("/v1/me"), searchParams])
  const header = {
    icon: FileTextIcon,
    title: "Angebote",
  }
  if (me.managed) {
    const page = await api<ExternalQuotePage>(
      `/v1/external-quotes?${pageQuery(params, "externalQuotes")}`
    )
    return (
      <>
        <PageHeader {...header} />
        <ExternalQuotes page={page} staff />
      </>
    )
  }
  const [
    page,
    customers,
    articles,
    members,
    taxSettings,
    branding,
    numberRanges,
    textTemplates,
  ] = await Promise.all([
    api<QuotePage>(`/v1/quotes?${pageQuery(params, "quotes")}`),
    api<CustomerPage>("/v1/customers?limit=200"),
    optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
    optionalFeature(api<Members>("/v1/members?all=1")),
    optionalFeature(api<TaxSettings>("/v1/tax-settings")),
    optionalFeature(api<Branding>("/v1/branding")),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
    optionalFeature(api<{ items: TextTemplate[] }>("/v1/text-templates")),
  ])
  const db = await loadDatabase("quotes")
  const nextQuoteNumber =
    numberRanges?.items?.find((r) => r.kind === "quote")?.preview ?? null
  return (
    <>
      <PageHeader
        {...header}
        description="Erstelle Angebote, hole Freigaben ein und verfolge, was angenommen wird."
      />
      <ObjectDatabase
        object="quotes"
        records={db.records}
        total={db.total}
        properties={db.properties}
        defaults={quoteViews}
        views={db.views}
        newAction={
          <>
            {canWriteSales(me) && (
              <QuoteDialog
                action={createQuote}
                articles={articles?.items ?? []}
                members={members?.items ?? []}
                templates={textTemplates?.items ?? []}
                taxSettings={taxSettings ?? null}
                branding={branding ?? null}
                ourRef={me.externalRef}
                nextQuoteNumber={nextQuoteNumber}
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
                validUntil={defaultValidUntil()}
              />
            )}
          </>
        }
        lead={{
          id: "list",
          name: "Liste",
          icon: <ListIcon />,
          content: (
            <ListView>
              <ListToolbar list="quotes" />
              <QuoteTable
                quotes={page.items}
                staff
                canWrite={canWriteSales(me)}
              />
              <Pager total={page.total} />
            </ListView>
          ),
        }}
      />
    </>
  )
}
