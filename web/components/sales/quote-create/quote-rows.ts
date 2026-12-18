import { makeRowKey } from "@/components/documents/position-list"
import type { Article, Quote } from "@/lib/api"
import { splitItemTitleAndDescription } from "@/lib/item-description"
import {
  centsToInput,
  discountTaxBases,
  divRound,
  lineDiscount,
  lineNet,
  milliToInput,
  parseDecimal,
} from "@/lib/money"

export type StudioQuoteRow = {
  /** Nur im Dialog: stabiler Schlüssel für Liste, Papier und Bearbeiten-Dialog. */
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
  optional: boolean
}

/** Startpositionen aus einem vorhandenen Angebotsentwurf. */
export function initialStudioRows(
  quote: Quote | undefined,
  articles: Article[],
  isSmallBusiness: boolean
): StudioQuoteRow[] {
  if (quote?.items && quote.items.length > 0) {
    return quote.items.map((item, i) => {
      const matched = articles.find(
        (a) => a.id === item.articleId || item.description.startsWith(a.name)
      )
      return {
        rowKey: makeRowKey(`init-${i}`),
        articleId: item.articleId || matched?.id || "",
        articleNumber: matched?.number,
        description: item.description,
        quantity: milliToInput(item.quantityMilli),
        unit: item.unit,
        price: centsToInput(item.priceCents),
        discountMode: item.discountPercent ? "percent" : "eur",
        discountValue:
          item.discountPercent || item.discountCents
            ? centsToInput(item.discountPercent || item.discountCents || 0)
            : "",
        taxRate: isSmallBusiness ? 0 : item.taxRate,
        optional: item.optional,
      }
    })
  }
  return []
}

/** Berechnet Positionsbeträge, Angebotsrabatt und USt.-Aufteilung je Steuersatz (optionale Positionen zählen nicht mit). */
export function computeQuoteTotals(
  items: StudioQuoteRow[],
  isSmallBusiness: boolean,
  discount: string
) {
  const parsedRows = items.map((item) => {
    const qty = Math.max(0, parseDecimal(item.quantity || "0", 3) ?? 0)
    const price = Math.max(0, parseDecimal(item.price || "0", 2) ?? 0)
    const discount = Math.max(
      0,
      parseDecimal(item.discountValue || "0", 2) ?? 0
    )
    // Wie bei der Rechnung: Rabatt höchstens 100 % bzw. der Positionsbetrag, damit
    // die Vorschau nie negativ wird. Beim Speichern meldet actions.ts den Fehler.
    const base = Number(divRound(BigInt(qty) * BigInt(price), 1000n))
    const priceLine = {
      quantityMilli: qty,
      priceCents: price,
      ...(item.discountMode === "percent"
        ? { discountPercent: Math.min(10000, discount) }
        : { discountCents: Math.min(base, discount) }),
    }
    const effectiveRate = isSmallBusiness ? 0 : item.taxRate
    const { title: itemTitle, description: itemDesc } =
      splitItemTitleAndDescription(item.description)
    return {
      ...item,
      itemTitle,
      itemDesc,
      priceCents: price,
      lineNet: Number(lineNet(priceLine)),
      lineDiscount: Number(lineDiscount(priceLine)),
      effectiveRate,
    }
  })

  const subtotal = parsedRows.reduce(
    (acc, r) => (r.optional ? acc : acc + r.lineNet),
    0
  )
  const parsedDiscount = parseDecimal(discount || "0", 2)
  const invalidDiscount = parsedDiscount === null || parsedDiscount > subtotal
  const discountCents = invalidDiscount ? 0 : parsedDiscount
  const totalNet = subtotal - discountCents
  const rateTotals = new Map<number, bigint>()
  for (const r of parsedRows) {
    if (!r.optional) {
      rateTotals.set(
        r.effectiveRate,
        (rateTotals.get(r.effectiveRate) ?? 0n) + BigInt(r.lineNet)
      )
    }
  }
  let totalTax = 0
  const taxBreakdown: TaxBreakdownEntry[] = []
  for (const [rate, baseCents] of Array.from(
    discountTaxBases(rateTotals, BigInt(discountCents), BigInt(subtotal))
  ).sort((a, b) => b[0] - a[0])) {
    const taxCents = Number(divRound(baseCents * BigInt(rate), 10_000n))
    totalTax += taxCents
    if (rate > 0)
      taxBreakdown.push({ rate, baseCents: Number(baseCents), taxCents })
  }
  const totalGross = totalNet + totalTax

  return {
    parsedRows,
    subtotal,
    invalidDiscount,
    discountCents,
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

export type ParsedQuoteRow = ReturnType<
  typeof computeQuoteTotals
>["parsedRows"][number]
