import type { QuoteItem } from "@/lib/api"

const euro = new Intl.NumberFormat("de-DE", {
  style: "currency",
  currency: "EUR",
})
const decimal = new Intl.NumberFormat("de-DE", { maximumFractionDigits: 3 })

export const formatCents = (cents: number) => euro.format(cents / 100)

export function positionDiscountLabel(basisPoints?: number) {
  if (!basisPoints) return "Positionsrabatt"
  const percent = new Intl.NumberFormat("de-DE", {
    style: "percent",
    maximumFractionDigits: 2,
  })
  return `Positionsrabatt (${percent.format(basisPoints / 10_000)})`
}

export function formatAmount(cents: number, currency: string) {
  try {
    return (cents / 100).toLocaleString("de-DE", {
      style: "currency",
      currency,
    })
  } catch {
    return `${decimal.format(cents / 100)} ${currency}`
  }
}

export const formatQuantity = (milli: number) => decimal.format(milli / 1000)
const documentPeriods = new Map([
  ["sek", "Sekunde"],
  ["sekunde", "Sekunde"],
  ["sekunden", "Sekunde"],
  ["min", "Minute"],
  ["minute", "Minute"],
  ["minuten", "Minute"],
  ["std", "Stunde"],
  ["h", "Stunde"],
  ["stunde", "Stunde"],
  ["stunden", "Stunde"],
  ["tag", "Tag"],
  ["tage", "Tag"],
  ["tagen", "Tag"],
  ["woche", "Woche"],
  ["wochen", "Woche"],
  ["monat", "Monat"],
  ["monate", "Monat"],
  ["monaten", "Monat"],
  ["quartal", "Quartal"],
  ["quartale", "Quartal"],
  ["halbjahr", "Halbjahr"],
  ["halbjahre", "Halbjahr"],
  ["jahr", "Jahr"],
  ["jahre", "Jahr"],
  ["jahren", "Jahr"],
])

export function formatQuantityWithUnit(
  quantityMilli: number,
  unit: string,
  formatted = formatQuantity(quantityMilli)
) {
  const cleanUnit = unit.trim()
  const key = cleanUnit.toLowerCase().replace(/^pro /, "").replace(/\.$/, "")
  const period = documentPeriods.get(key)
  if (period) {
    return quantityMilli === 1000
      ? `pro ${period}`
      : `${formatted} × pro ${period}`
  }
  return cleanUnit ? `${formatted} ${cleanUnit}` : formatted
}

export const centsToInput = (cents: number) =>
  (cents / 100).toFixed(2).replace(".", ",")
export const milliToInput = (milli: number) =>
  String(milli / 1000).replace(".", ",")

/**
 * Deutsche Schreibweise mit Komma, optional mit Tausenderpunkten. Alles andere ist ungültig,
 * damit „12.500" nie als 12,5 gelesen wird.
 */
export function parseDecimal(input: string, digits: number): number | null {
  const match = /^(\d+|\d{1,3}(?:\.\d{3})+)(?:,(\d+))?$/.exec(input.trim())
  if (!match) return null
  const fraction = match[2] ?? ""
  if (fraction.length > digits) return null
  const value = Number(
    match[1].replaceAll(".", "") + fraction.padEnd(digits, "0")
  )
  return Number.isSafeInteger(value) ? value : null
}

/** Ganzzahlige Division mit kaufmännischer Rundung (half up) für BigInt. */
export const divRound = (n: bigint, d: bigint) => (n + d / 2n) / d

/** Vorschau; maßgeblich rechnet die API. */
export function discountTaxBases(
  bases: Map<number, bigint>,
  discount: bigint,
  net: bigint
) {
  if (discount === 0n) return bases
  const result = new Map<number, bigint>()
  let cumulative = 0n
  let allocated = 0n
  for (const [rate, base] of [...bases].sort(([a], [b]) => a - b)) {
    cumulative += base
    const next = divRound(cumulative * discount, net)
    result.set(rate, base - (next - allocated))
    allocated = next
  }
  return result
}

type LinePrice = Pick<
  QuoteItem,
  "quantityMilli" | "priceCents" | "discountCents" | "discountPercent"
>

export function lineDiscount(item: LinePrice) {
  const base = divRound(
    BigInt(item.quantityMilli) * BigInt(item.priceCents),
    1000n
  )
  return item.discountPercent
    ? divRound(base * BigInt(item.discountPercent), 10000n)
    : BigInt(item.discountCents ?? 0)
}

export function lineNet(item: LinePrice) {
  return (
    divRound(BigInt(item.quantityMilli) * BigInt(item.priceCents), 1000n) -
    lineDiscount(item)
  )
}
