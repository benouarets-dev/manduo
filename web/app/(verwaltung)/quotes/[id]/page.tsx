import Link from "next/link"
import { FileTextIcon } from "lucide-react"
import type { Metadata } from "next"

import { ExternalOfferView } from "@/components/billing/external-offer"
import { DocumentFactsCard } from "@/components/billing/document-detail-cards"
import { DocumentDetailLayout } from "@/components/billing/document-detail-layout"
import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import { PageHeader } from "@/components/page-header"
import { deliveryDefaults } from "@/lib/document-delivery"
import { billingLabels } from "@/components/projects/billing"
import { updateQuote } from "@/components/sales/actions"
import { Approvals } from "@/components/sales/approvals"
import { QuoteActions } from "@/components/sales/quote-actions"
import { QuoteDialog } from "@/components/sales/quote-dialog"
import { QuotePDFButton } from "@/components/sales/quote-pdf-button"
import { QuoteItems } from "@/components/sales/quote-items"
import { QuoteStatus } from "@/components/sales/status"
import {
  api,
  load,
  type ArticlePage,
  type Branding,
  type Customer,
  type ExternalOffer,
  type Me,
  type Members,
  type NumberRange,
  type Offer,
  type TaxSettings,
  type TextTemplate,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { splitItemTitleAndDescription } from "@/lib/item-description"
import { canManage, canWriteSales, optionalFeature } from "@/lib/roles"
import { ObjectProperties } from "@/components/objects/object-properties"

export const metadata: Metadata = { title: "Angebot" }

export default async function Page({
  params,
  searchParams,
}: PageProps<"/quotes/[id]">) {
  const [{ id }, query] = await Promise.all([params, searchParams])
  const me = await api<Me>("/v1/me")
  if (me.managed) {
    return (
      <ExternalOfferView
        offer={await load(
          api<ExternalOffer>(`/v1/external-quotes/${encodeURIComponent(id)}`)
        )}
        staff
        createProjectOpen={query.project === "new"}
      />
    )
  }
  const [
    quote,
    articles,
    members,
    taxSettings,
    branding,
    textTemplates,
    numberRanges,
  ] = await Promise.all([
    load(api<Offer>(`/v1/quotes/${encodeURIComponent(id)}`)),
    optionalFeature(api<ArticlePage>("/v1/articles?limit=200")),
    optionalFeature(api<Members>("/v1/members?all=1")),
    optionalFeature(api<TaxSettings>("/v1/tax-settings")),
    optionalFeature(api<Branding>("/v1/branding")),
    optionalFeature(api<{ items: TextTemplate[] }>("/v1/text-templates")),
    optionalFeature(api<{ items: NumberRange[] }>("/v1/number-ranges")),
  ])
  const customer = await optionalFeature(
    api<Customer>(`/v1/customers/${encodeURIComponent(quote.customerId)}`)
  )
  const draft = quote.status === "draft"
  const writable = canWriteSales(me)
  const pdfQuery = new URLSearchParams({
    revision: String(quote.revision),
    selection: quote.selection.join(","),
  }).toString()
  const pdfUrl = `/quotes/${encodeURIComponent(id)}/pdf?${pdfQuery}`
  const delivery =
    writable && (draft || quote.status === "sent")
      ? await deliveryDefaults({
          kind: "quote",
          label: "Angebot",
          number: quote.number,
          date: quote.date,
          validUntil: quote.validUntil,
          customerId: quote.customerId,
          me,
        })
      : undefined
  return (
    <>
      <PageHeader icon={FileTextIcon} title={quote.title || "Angebot"}>
        {writable && draft && (
          <QuoteDialog
            nextQuoteNumber={
              numberRanges?.items.find((range) => range.kind === "quote")
                ?.preview
            }
            key={`edit-${quote.version}-${query.edit === "1"}`}
            defaultOpen={query.edit === "1"}
            action={updateQuote.bind(null, id, quote.version)}
            quote={quote}
            articles={articles?.items ?? []}
            members={members?.items ?? []}
            templates={textTemplates?.items ?? []}
            validUntil={quote.validUntil}
            taxSettings={taxSettings ?? null}
            branding={branding ?? null}
            ourRef={me.externalRef}
            customers={
              customer
                ? [
                    {
                      id: customer.id,
                      name: customer.displayName,
                      primaryContact: customer.primaryContact,
                      kind: customer.kind,
                      street: customer.street,
                      postalCode: customer.postalCode,
                      city: customer.city,
                      vatId: customer.vatId,
                    },
                  ]
                : undefined
            }
          />
        )}
        {writable ? (
          <QuoteActions
            key={quote.version}
            id={id}
            version={quote.version}
            status={quote.status}
            number={quote.number}
            revision={quote.revision}
            pdfUrl={pdfUrl}
            delivery={delivery}
            acceptance={{
              expired: quote.expired,
              options: quote.items.flatMap((item, index) =>
                item.optional
                  ? [
                      {
                        index,
                        label: splitItemTitleAndDescription(item.description)
                          .title,
                        selected: quote.selection.includes(index),
                      },
                    ]
                  : []
              ),
            }}
          />
        ) : (
          <QuotePDFButton
            id={id}
            revision={quote.revision}
            selection={quote.selection}
          />
        )}
      </PageHeader>
      <DocumentDetailLayout
        panel={
          <DocumentFactsCard
            label="Angebotsdetails"
            title="Details"
            footer={
              <>
                <h3 className="px-1.5 pb-1 text-xs font-medium text-muted-foreground">
                  Weitere Felder
                </h3>
                <ObjectProperties
                  object="quotes"
                  id={id}
                  canManage={canManage(me)}
                  compact
                />
              </>
            }
            facts={[
              {
                label: "Kunde",
                value: (
                  <Link
                    href={`/customers/${quote.customerId}`}
                    className="underline-offset-4 hover:underline"
                  >
                    {quote.customer}
                  </Link>
                ),
              },
              ...(quote.number
                ? [{ label: "Angebotsnummer", value: quote.number }]
                : []),
              { label: "Status", value: <QuoteStatus quote={quote} /> },
              { label: "Version", value: quote.revision },
              { label: "Abrechnung", value: billingLabels[quote.billing] },
              { label: "Angebotsdatum", value: formatDate(quote.date) },
              { label: "Gültig bis", value: formatDate(quote.validUntil) },
              ...(quote.acceptedOn
                ? [
                    {
                      label: "Angenommen am",
                      value: formatDate(quote.acceptedOn),
                    },
                  ]
                : []),
            ]}
          />
        }
        preview={
          <PdfDocumentViewer
            src={pdfUrl}
            title="Angebotsvorschau"
            badge={`Version ${quote.revision}`}
            showDownload={false}
          />
        }
      >
        <QuoteItems offer={quote} embedded />
        <Approvals approvals={quote.approvals} />
      </DocumentDetailLayout>
    </>
  )
}
