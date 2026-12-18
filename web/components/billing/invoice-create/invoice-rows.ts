import type { Article, Invoice, Quote } from "@/lib/api"
import { splitItemTitleAndDescription } from "@/lib/item-description"
import { centsToInput, divRound, milliToInput, parseDecimal } from "@/lib/money"

export type StudioInvoiceRow = {
  rowKey: string
  articleId: string
  articleNumber?: string
  description: string
  quantity: string
  unit: string
  price: string
  discountMode: "eur" | "percent"
  discountValue: string
  taxRate: number
}

export function makeRowKey(seed?: string): string {
  return `${seed ?? "row"}-${Math.random().toString(36).slice(2, 9)}`
}

/** Startpositionen aus einem vorhandenen Rechnungsentwurf. */
export function initialStudioRows(
  invoice: Invoice | undefined,
  articles: Article[],
  isSmallBusiness: boolean
): StudioInvoiceRow[] {
  if (invoice?.items && invoice.items.length > 0) {
    return invoice.items.map((it, i) => {
      const matched = articles.find(
        (a) => a.id === it.articleId || a.name === it.name
      )
      const hasPct = (it.discountPercent ?? 0) > 0
      const hasCents = (it.discountCents ?? 0) > 0
      return {
        rowKey: makeRowKey(`init-${i}`),
        articleId: it.articleId || matched?.id || "",
        articleNumber: matched?.number,
        description: it.text ? `${it.name}\n${it.text}` : it.name,
        quantity: milliToInput(it.quantityMilli),
        unit: it.unit,
        price: centsToInput(it.priceCents),
        discountMode: hasPct ? "percent" : "eur",
        discountValue: hasPct
          ? centsToInput(it.discountPercent ?? 0)
          : hasCents
            ? centsToInput(it.discountCents ?? 0)
            : "",
        taxRate: isSmallBusiness ? 0 : it.taxRate,
      }
    })
  }
  return []
}

/** Übernimmt alle nicht-optionalen Angebotspositionen, die einem Inventar-Artikel zugeordnet werden können. */
export function quoteToStudioRows(
  quote: Quote,
  articles: Article[],
  taxLockedToZero: boolean
): StudioInvoiceRow[] {
  const imported: StudioInvoiceRow[] = []
  for (const qItem of quote.items ?? []) {
    if (qItem.optional) continue
    const matched = articles.find(
      (a) =>
        !a.archivedAt &&
        (a.id === qItem.articleId || qItem.description.startsWith(a.name))
    )
    if (!matched) continue
    imported.push({
      rowKey: makeRowKey(matched.id),
      articleId: matched.id,
      articleNumber: matched.number,
      description: qItem.description,
      quantity: milliToInput(qItem.quantityMilli),
      unit: qItem.unit || matched.unit || "Stk",
      price: centsToInput(qItem.priceCents),
      discountMode: qItem.discountPercent ? "percent" : "eur",
      discountValue:
        qItem.discountPercent || qItem.discountCents
          ? centsToInput(qItem.discountPercent || qItem.discountCents || 0)
          : "",
      taxRate: taxLockedToZero ? 0 : qItem.taxRate,
    })
  }
  return imported
}

/** Berechnet Positionsbeträge, Rechnungsrabatt und USt.-Aufteilung je Steuersatz. */
export function computeInvoiceTotals(
  items: StudioInvoiceRow[],
  taxLockedToZero: boolean,
  invoiceDiscount: string
) {
  const parsedRows = items.map((item) => {
    const qtyMilli = Math.max(0, parseDecimal(item.quantity || "0", 3) ?? 0)
    const price = Math.max(0, parseDecimal(item.price || "0", 2) ?? 0)
    const baseLineNet = Number(
      divRound(BigInt(qtyMilli) * BigInt(price), 1000n)
    )
    const rawDisc = parseDecimal(item.discountValue || "0", 2) ?? 0
    let discountCents = 0
    let discountPercent = 0
    if (rawDisc > 0) {
      if (item.discountMode === "percent") {
        discountPercent = Math.min(10000, rawDisc)
        discountCents = Number(
          divRound(BigInt(baseLineNet) * BigInt(discountPercent), 10_000n)
        )
      } else {
        discountCents = Math.min(baseLineNet, rawDisc)
      }
    }
    const lineNet = Math.max(0, baseLineNet - discountCents)
    const effectiveRate = taxLockedToZero ? 0 : item.taxRate
    const { title: firstLine, description: subtext } =
      splitItemTitleAndDescription(item.description)
    return {
      ...item,
      qtyMilli,
      firstLine,
      subtext,
      priceCents: price,
      discountCents,
      discountPercent,
      lineNet,
      effectiveRate,
    }
  })

  const subtotal = parsedRows.reduce((acc, row) => acc + row.lineNet, 0)
  const parsedInvoiceDiscount = parseDecimal(invoiceDiscount || "0", 2)
  const invalidInvoiceDiscount =
    parsedInvoiceDiscount === null ||
    parsedInvoiceDiscount < 0 ||
    parsedInvoiceDiscount > subtotal
  const invoiceDiscountCents = invalidInvoiceDiscount
    ? 0
    : parsedInvoiceDiscount
  const totalNet = subtotal - invoiceDiscountCents
  const rateTotals = new Map<number, number>()
  for (const row of parsedRows) {
    rateTotals.set(
      row.effectiveRate,
      (rateTotals.get(row.effectiveRate) ?? 0) + row.lineNet
    )
  }
  if (invoiceDiscountCents > 0) {
    let cumulativeNet = 0n
    let allocatedDiscount = 0
    for (const rate of [0, 700, 1900]) {
      const base = rateTotals.get(rate) ?? 0
      cumulativeNet += BigInt(base)
      const nextDiscount = Number(
        divRound(cumulativeNet * BigInt(invoiceDiscountCents), BigInt(subtotal))
      )
      rateTotals.set(rate, base - (nextDiscount - allocatedDiscount))
      allocatedDiscount = nextDiscount
    }
  }
  let totalTax = 0
  const taxBreakdown: TaxBreakdownEntry[] = []
  for (const [rate, baseCents] of Array.from(rateTotals.entries()).sort(
    (a, b) => b[0] - a[0]
  )) {
    const taxCents = Number(divRound(BigInt(baseCents) * BigInt(rate), 10_000n))
    totalTax += taxCents
    if (rate > 0) taxBreakdown.push({ rate, baseCents, taxCents })
  }
  const totalGross = totalNet + totalTax

  return {
    parsedRows,
    subtotal,
    invalidInvoiceDiscount,
    invoiceDiscountCents,
    totalNet,
    totalTax,
    taxBreakdown,
    totalGross,
  }
}

export type TaxBreakdownEntry = {
  rate: number
  baseCents: number
  taxCents: number
}

export type ParsedInvoiceRow = ReturnType<
  typeof computeInvoiceTotals
>["parsedRows"][number]
