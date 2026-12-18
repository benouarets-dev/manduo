import type { Expense, ExpenseItem, ReceiptScanResult } from "@/lib/api"
import { parseDecimal } from "@/lib/money"
import {
  findSKRCategory,
  skrCodeFor,
  type SKRChart,
} from "@/lib/skr-categories"

export type DraftItem = {
  key: string
  category: string
  accountCode: string
  description: string
  amount: string
  taxRate: string
}

export function todayISO() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`
}

export function centsToInput(cents: number): string {
  if (!Number.isFinite(cents)) return "0,00"
  return (cents / 100).toFixed(2).replace(".", ",")
}

export function makeKey() {
  return Math.random().toString(36).slice(2, 10)
}

export function sourceLabel(source: ReceiptScanResult["source"]): string {
  switch (source) {
    case "xml":
      return "XRechnung / XML erkannt"
    case "zugferd":
      return "ZUGFeRD-PDF erkannt"
    case "mistral":
      return "Mit Mistral Document AI gelesen"
    case "pdf_text":
      return "PDF-Text analysiert"
    case "ocr":
      return "Beleg per OCR gescannt"
    default:
      return "Dateiname ausgewertet"
  }
}

/** Auswahlwert für Ausgaben, die aus privatem Geld bezahlt wurden (Privateinlage). */
export const PAID_PRIVATELY = "__private__"

export function initialDraftItems(
  expense: Expense | null | undefined,
  chart: SKRChart
): DraftItem[] {
  if (expense?.items && expense.items.length > 0) {
    return expense.items.map((it, idx) => {
      const matched = findSKRCategory(it.accountCode || it.category, chart)
      return {
        key: `existing-${idx}`,
        category: it.category || expense.category || "Software Abos & Lizenzen",
        accountCode:
          it.accountCode || (matched ? skrCodeFor(matched, chart) : ""),
        description: it.description || "",
        amount: centsToInput(it.netCents),
        taxRate: String(it.taxRate ?? 1900),
      }
    })
  }
  if (expense) {
    const matched = findSKRCategory(expense.category, chart)
    return [
      {
        key: "existing-0",
        category: expense.category || "Software Abos & Lizenzen",
        accountCode: matched ? skrCodeFor(matched, chart) : "",
        description: expense.title,
        amount: centsToInput(expense.netCents),
        taxRate: String(expense.taxRate ?? 1900),
      },
    ]
  }
  return [
    {
      key: "row-1",
      category: "Software Abos & Lizenzen",
      accountCode: chart === "SKR03" ? "4964" : "6837",
      description: "",
      amount: "",
      taxRate: "1900",
    },
  ]
}

/** Live-Berechnung der Summen je Eingabebasis (Brutto oder Netto). */
export function computeExpenseTotals(
  items: DraftItem[],
  amountMode: "net" | "gross"
) {
  let totalNet = 0
  let totalTax = 0
  let totalGross = 0
  const normalizedItems: ExpenseItem[] = []

  for (const row of items) {
    const rawCents = parseDecimal(row.amount || "0", 2) ?? 0
    const rate = Number.parseInt(row.taxRate || "1900", 10) || 0
    let netCents = 0
    let taxCents = 0
    let grossCents = 0
    if (amountMode === "gross") {
      grossCents = Math.max(0, rawCents)
      netCents =
        rate > 0
          ? Math.round((grossCents * 10000) / (10000 + rate))
          : grossCents
      taxCents = grossCents - netCents
    } else {
      netCents = Math.max(0, rawCents)
      taxCents = Math.round((netCents * rate) / 10000)
      grossCents = netCents + taxCents
    }
    totalNet += netCents
    totalTax += taxCents
    totalGross += grossCents
    normalizedItems.push({
      category: row.category || "Sonstiges",
      accountCode: row.accountCode || undefined,
      description: row.description.trim(),
      netCents,
      taxRate: rate,
      taxCents,
      grossCents,
    })
  }
  return { totalNet, totalTax, totalGross, normalizedItems }
}
