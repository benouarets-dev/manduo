import type { Article } from "@/lib/api"
import { formatQuantityWithUnit } from "@/lib/money"

export const STANDARD_DOCUMENT_UNITS = [
  "pauschal",
  "Stk",
  "Std",
  "Pauschale",
  "Tag",
  "Monat",
  "Jahr",
  "km",
  "m",
  "m²",
  "kg",
  "L",
] as const

const eurNumberFmt = new Intl.NumberFormat("de-DE", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

/** Formatiert Cent-Beträge im DIN-5008-Referenzstil mit ISO-Währungscode (z. B. „170,00 EUR“). */
export function formatEUR(cents: number): string {
  return `${eurNumberFmt.format(cents / 100)} EUR`
}

/** Formatiert Menge + Einheit im Referenzstil („pauschal“ oder „1,00 Stk“). */
export function formatDocumentQty(quantityMilli: number, unit: string): string {
  const cleanUnit = unit.trim()
  if (
    (cleanUnit.toLowerCase() === "pauschal" ||
      cleanUnit.toLowerCase() === "pauschale") &&
    quantityMilli === 1000
  ) {
    return "pauschal"
  }
  const value = quantityMilli / 1000
  const formatted = new Intl.NumberFormat("de-DE", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 3,
  }).format(value)
  return formatQuantityWithUnit(quantityMilli, cleanUnit, formatted)
}

type UnitChoice = {
  value: string
  label: string
  priceCents?: number
}

/**
 * Baut eine vollständige, immer auswählbare Einheitenliste für Positionen:
 * Artikel-Grundeinheit + konfigurierte Preisvarianten + gängige Standardeinheiten (z. B. Pauschale, Std, Tag).
 */
export function buildUnitOptions(
  article?: Article,
  currentUnit?: string
): UnitChoice[] {
  const out: UnitChoice[] = []
  const seen = new Set<string>()
  const push = (value: string, label?: string, priceCents?: number) => {
    const clean = value.trim()
    if (!clean || seen.has(clean.toLowerCase())) return
    seen.add(clean.toLowerCase())
    out.push({ value: clean, label: label || clean, priceCents })
  }

  if (article?.unit) {
    push(article.unit, article.unit, article.priceCents)
  }
  for (const v of article?.unitVariants ?? []) {
    push(v.unit, v.label || v.unit, v.priceCents ?? article?.priceCents)
  }
  if (currentUnit) {
    push(currentUnit, currentUnit)
  }
  for (const u of STANDARD_DOCUMENT_UNITS) {
    push(u, u)
  }
  return out
}

/** Verschiebt ein Element per Drag & Drop sauber an eine neue Position. */
export function reorderList<T>(list: T[], fromIdx: number, toIdx: number): T[] {
  if (
    fromIdx === toIdx ||
    fromIdx < 0 ||
    toIdx < 0 ||
    fromIdx >= list.length ||
    toIdx >= list.length
  ) {
    return list
  }
  const next = [...list]
  const [moved] = next.splice(fromIdx, 1)
  next.splice(toIdx, 0, moved)
  return next
}

/**
 * Layout-neutrales Inline-Eingabefeld direkt auf dem A4-Papier:
 * Im Ruhezustand komplett unsichtbar (0px Rahmen/Padding), erst bei Hover/Fokus erscheint ein dezenter Ring.
 */
export const paperInputClass =
  "w-full border-0 bg-transparent p-0 m-0 outline-none shadow-none rounded-[2px] transition-shadow hover:ring-1 hover:ring-ring/50 focus:ring-1 focus:ring-ring/80 focus:bg-muted/35 placeholder:text-slate-400/80"

type TablePageSlice<T> = {
  rows: { item: T; globalIndex: number }[]
  showTotals: boolean
}

/**
 * Verteilt Positionen und Summenblock bei langen Rechnungen und Angeboten sauber auf Folgeseiten.
 */
export function paginateDocumentRows<T>(
  rows: T[],
  estimateRowWeight: (row: T) => number,
  page1Capacity = 16,
  nextPageCapacity = 28,
  totalsWeight = 6
): TablePageSlice<T>[] {
  if (rows.length === 0) {
    return [{ rows: [], showTotals: true }]
  }
  const pages: {
    rows: { item: T; globalIndex: number }[]
    used: number
    capacity: number
  }[] = [{ rows: [], used: 0, capacity: page1Capacity }]

  rows.forEach((item, globalIndex) => {
    const w = estimateRowWeight(item)
    const cur = pages[pages.length - 1]
    if (cur.rows.length > 0 && cur.used + w > cur.capacity) {
      pages.push({
        rows: [{ item, globalIndex }],
        used: w,
        capacity: nextPageCapacity,
      })
    } else {
      cur.rows.push({ item, globalIndex })
      cur.used += w
    }
  })

  const slices: TablePageSlice<T>[] = pages.map((p) => ({
    rows: p.rows,
    showTotals: false,
  }))
  const last = pages[pages.length - 1]
  if (last.used + totalsWeight <= last.capacity) {
    slices[slices.length - 1].showTotals = true
  } else {
    slices.push({ rows: [], showTotals: true })
  }
  return slices
}
