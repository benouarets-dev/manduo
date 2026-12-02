import { OptionalToggle } from "./optional-toggle"
import {
  DocumentPositionName,
  DocumentPositionsCard,
} from "@/components/billing/document-detail-cards"
import type { Offer } from "@/lib/api"
import { splitItemTitleAndDescription } from "@/lib/item-description"
import { smallBusinessTaxNote } from "@/lib/tax-display"
import {
  formatCents,
  formatQuantityWithUnit,
  lineDiscount,
  lineNet,
  positionDiscountLabel,
} from "@/lib/money"

export function quoteTotals(
  quote: Pick<Offer, "totals" | "taxRegime" | "discountCents">
) {
  const { netCents, taxCents, grossCents } = quote.totals
  const taxFree = quote.taxRegime === "small_business"
  return [
    ...(quote.discountCents
      ? [
          {
            label: "Zwischensumme netto",
            value: formatCents(netCents + quote.discountCents),
          },
          {
            label: "Angebotsrabatt (netto)",
            value: formatCents(-quote.discountCents),
          },
        ]
      : []),
    {
      label: taxFree ? "Gesamtbetrag netto" : "Summe netto",
      value: formatCents(netCents),
    },
    ...(!taxFree
      ? [{ label: "Umsatzsteuer", value: formatCents(taxCents) }]
      : []),
    {
      label: taxFree ? "Gesamtbetrag brutto" : "Gesamt (brutto)",
      value: formatCents(grossCents),
      strong: true,
    },
  ]
}

/** Positionen und Summen eines Angebots. */
export function QuoteItems({
  offer,
  selectable,
  embedded = false,
}: {
  offer: Offer
  /** Optionale Positionen lassen sich auswählen. */
  selectable?: boolean
  embedded?: boolean
}) {
  const taxFree = offer.taxRegime === "small_business"
  return (
    <DocumentPositionsCard
      label="Angebotssummen"
      embedded={embedded}
      taxNote={taxFree ? smallBusinessTaxNote : undefined}
      totals={quoteTotals(offer)}
      rows={offer.items.map((item, index) => {
        const { title, description } = splitItemTitleAndDescription(
          item.description
        )
        const discount = Number(lineDiscount(item))
        return [
          <div key="d" className="flex items-start gap-2">
            {item.optional && selectable && (
              <OptionalToggle
                index={index}
                selection={offer.selection}
                label={title || item.description}
              />
            )}
            <DocumentPositionName
              name={title || item.description}
              text={description}
              optional={item.optional}
            />
          </div>,
          formatQuantityWithUnit(item.quantityMilli, item.unit),
          formatCents(item.priceCents),
          ...(!taxFree ? [`${item.taxRate / 100} %`] : []),
          <div key="net" className="font-medium">
            {formatCents(Number(lineNet(item)))}
            {discount > 0 && (
              <div className="text-xs font-normal text-muted-foreground">
                {positionDiscountLabel(item.discountPercent)}{" "}
                {formatCents(-discount)}
              </div>
            )}
          </div>,
        ]
      })}
    />
  )
}
