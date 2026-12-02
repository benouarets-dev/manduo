import { quoteTotals } from "@/components/sales/quote-items"
import { smallBusinessTaxNote } from "@/lib/tax-display"
import Link from "next/link"

import { QuoteActions } from "./quote-actions"
import { QuoteStatus } from "./status"
import { DataTable } from "@/components/data-table"
import { PositionsDialog } from "@/components/positions-dialog"
import type { Quote } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents, formatQuantityWithUnit, lineNet } from "@/lib/money"

export function QuoteTable({
  quotes,
  staff,
  canWrite,
}: {
  quotes: Quote[]
  staff?: boolean
  canWrite?: boolean
}) {
  return (
    <DataTable
      compact
      numericColumns={staff ? [3, 4] : [2, 3]}
      columns={[
        "Nummer",
        "Titel",
        ...(staff ? ["Kunde"] : []),
        "Netto",
        "Brutto",
        "Gültig bis",
        "Status",
        "",
      ]}
      empty="Noch keine Angebote."
      rows={quotes.map((quote) => [
        <Link
          key="n"
          href={`/quotes/${quote.id}`}
          className="font-medium text-kumo-link hover:underline"
        >
          {quote.number ?? "Entwurf"}
        </Link>,
        quote.title || "–",
        ...(staff
          ? [
              <Link
                key="c"
                href={`/customers/${quote.customerId}`}
                className="text-kumo-link hover:underline"
              >
                {quote.customer}
              </Link>,
            ]
          : []),
        formatCents(quote.totals.netCents),
        formatCents(quote.totals.grossCents),
        formatDate(quote.validUntil),
        <QuoteStatus key="s" quote={quote} />,
        staff ? (
          <QuoteActions
            key={`${quote.id}:${quote.version}`}
            id={quote.id}
            status={quote.status}
            number={quote.number}
            revision={quote.revision}
            version={quote.version}
            pdfUrl={`/quotes/${quote.id}/pdf?${new URLSearchParams({ revision: String(quote.revision) })}`}
            tableRow={{
              href: `/quotes/${quote.id}`,
              editHref:
                canWrite && quote.status === "draft"
                  ? `/quotes/${quote.id}?edit=1`
                  : undefined,
              canWrite: Boolean(canWrite),
            }}
          />
        ) : (
          <PositionsDialog
            key="preview"
            title={quote.number ?? (quote.title || "Angebotsentwurf")}
            description={quote.title}
            status={<QuoteStatus quote={quote} />}
            facts={[
              { label: "Gültig bis", value: formatDate(quote.validUntil) },
            ]}
            positions={quote.items.map((item) => ({
              name: item.description,
              quantity: formatQuantityWithUnit(item.quantityMilli, item.unit),
              price: formatCents(item.priceCents),
              tax:
                quote.taxRegime === "small_business"
                  ? undefined
                  : `${item.taxRate / 100} %`,
              net: formatCents(Number(lineNet(item))),
              optional: item.optional,
            }))}
            totals={quoteTotals(quote)}
            taxNote={
              quote.taxRegime === "small_business"
                ? smallBusinessTaxNote
                : undefined
            }
          />
        ),
      ])}
    />
  )
}
