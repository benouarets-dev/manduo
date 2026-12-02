import type { Total } from "@/components/positions-list"
import type { ExternalQuote, Invoice } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { smallBusinessTaxNote } from "@/lib/tax-display"
import {
  formatAmount,
  formatQuantityWithUnit,
  positionDiscountLabel,
} from "@/lib/money"

/** Positionen und Summen eines Belegs aus sevDesk. */
export function documentPositions(
  document: Invoice | ExternalQuote,
  { showLineTax = false }: { showLineTax?: boolean } = {}
) {
  const amount = (cents: number) => formatAmount(cents, document.currency)
  const counted = document.items.filter((item) => !item.optional)
  const discountSign =
    document.netCents < 0 ||
    ["cancellation", "credit_note"].includes(document.type)
      ? -1
      : 1
  const invoiceDiscount = counted.reduce(
    (sum, item) => sum + (item.invoiceDiscountCents ?? 0),
    0
  )
  const externalDiscount =
    document.netCents - counted.reduce((sum, item) => sum + item.netCents, 0)
  const taxFree =
    "taxRegime" in document && document.taxRegime === "small_business"
  const rates = new Set(document.items.map((item) => item.taxRate))
  const single = rates.size === 1
  const taxLabel = single
    ? `Umsatzsteuer (${[...rates][0] / 100} %)`
    : "Umsatzsteuer"
  const totals: Total[] = []
  if (invoiceDiscount > 0) {
    totals.push(
      {
        label: "Zwischensumme netto",
        value: amount(document.netCents + discountSign * invoiceDiscount),
      },
      {
        label: "Rechnungsrabatt (netto)",
        value: amount(-discountSign * invoiceDiscount),
      }
    )
  } else if (externalDiscount !== 0 && counted.length > 0) {
    totals.push({ label: "Rabatt", value: amount(externalDiscount) })
  }
  totals.push({
    label: taxFree
      ? "Gesamtbetrag netto"
      : showLineTax
        ? "Summe netto"
        : "Netto",
    value: amount(document.netCents),
  })
  if (!taxFree)
    totals.push({ label: taxLabel, value: amount(document.taxCents) })
  totals.push({
    label: taxFree
      ? "Gesamtbetrag brutto"
      : showLineTax
        ? "Gesamt (brutto)"
        : "Gesamt",
    value: amount(document.grossCents),
    strong: true,
  })
  if (document.type !== "quote" && document.paidCents > 0) {
    totals.push({ label: "Bezahlt", value: amount(document.paidCents) })
    const rest = document.grossCents - document.paidCents
    if (rest > 0 && document.status !== "cancelled") {
      totals.push({ label: "Offen", value: amount(rest) })
    }
  }
  return {
    positions: document.items.map((item) => ({
      name: item.name,
      text: item.text,
      quantity: formatQuantityWithUnit(item.quantityMilli, item.unit),
      price: amount(item.priceCents),
      tax:
        taxFree || (single && !showLineTax)
          ? undefined
          : `${item.taxRate / 100} %`,
      net: amount(
        item.netCents + discountSign * (item.invoiceDiscountCents ?? 0)
      ),
      discount: item.discountCents
        ? `${positionDiscountLabel(item.discountPercent)} ${amount(-discountSign * item.discountCents)}`
        : undefined,
      optional: item.optional,
    })),
    totals,
    taxNote: taxFree ? smallBusinessTaxNote : undefined,
  }
}

export function documentFacts(
  document: Invoice | ExternalQuote,
  staff?: boolean
) {
  return [
    ...(staff ? [{ label: "Kunde", value: document.customer }] : []),
    { label: "Datum", value: formatDate(document.date) },
    ...("serviceDate" in document && document.serviceDate
      ? [{ label: "Leistungsdatum", value: formatDate(document.serviceDate) }]
      : []),
    ...("advanceReceivedOn" in document && document.advanceReceivedOn
      ? [
          {
            label: "Vereinnahmt am",
            value: formatDate(document.advanceReceivedOn),
          },
        ]
      : []),
    ...(document.dueDate
      ? [{ label: "Fällig", value: formatDate(document.dueDate) }]
      : []),
    ...("quoteNumber" in document && document.quoteNumber
      ? [{ label: "Angebots-Nr.", value: document.quoteNumber }]
      : []),
    ...("externalReference" in document && document.externalReference
      ? [{ label: "Externe Referenz", value: document.externalReference }]
      : []),
  ]
}
