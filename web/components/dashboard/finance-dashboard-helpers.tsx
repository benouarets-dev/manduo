import {
  FileTextIcon,
  LandmarkIcon,
  PackageIcon,
  ReceiptIcon,
  UserIcon,
} from "lucide-react"

import type { ChartConfig } from "@/components/ui/chart"
import { formatCents } from "@/lib/money"

export const barChartConfig: ChartConfig = {
  beforeTax: { label: "Gewinn vor Steuern", color: "var(--chart-1)" },
  afterTax: {
    label: "Gewinn nach geschätzten Steuern",
    color: "var(--chart-2)",
  },
}

/** Tooltip-Zeile im Stil der übrigen Oberfläche: Farbe, Bezeichnung, Betrag in Euro. */
export function euroTooltipRow(
  value: unknown,
  name: unknown,
  item: { color?: string; payload?: { color?: string; fill?: string } }
) {
  const key = String(name)
  const label =
    key in barChartConfig
      ? String(barChartConfig[key as keyof typeof barChartConfig].label)
      : key
  return (
    <div className="flex w-full items-center gap-2">
      <span
        className="size-2.5 shrink-0 rounded-[2px]"
        style={{
          backgroundColor:
            item.payload?.color ?? item.payload?.fill ?? item.color,
        }}
      />
      <span className="text-muted-foreground">{label}</span>
      <span className="ml-auto pl-3 font-mono font-medium text-foreground tabular-nums">
        {formatCents(Math.round(Number(value ?? 0) * 100))}
      </span>
    </div>
  )
}

// Datenreihen aus der Manduo-Palette; Rang 1 trägt den Akzent.
const SERIES_COLORS = [
  "var(--chart-1)",
  "var(--chart-2)",
  "var(--chart-3)",
  "var(--chart-4)",
  "var(--m-text-faint)",
]
export const CUSTOMER_COLORS = SERIES_COLORS
export const EXPENSE_COLORS = SERIES_COLORS

/** Zeitraum- und Filterauswahl in der Fußzeile jeder Karte. */
export const footerSelectClass = "min-w-40"

export function formatAxisEuro(euros: number): string {
  const abs = Math.abs(euros)
  const sign = euros < 0 ? "−" : ""
  if (abs >= 1_000_000) {
    return `${sign}${(abs / 1_000_000).toFixed(1).replace(".", ",")} Mio €`
  }
  if (abs >= 1_000) {
    const k = abs / 1_000
    return `${sign}${Number.isInteger(k) ? k : k.toFixed(1).replace(".", ",")}k €`
  }
  return `${sign}${Math.round(abs)} €`
}

export function formatActivityDate(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const day = d.getDate()
  const month = d.toLocaleDateString("de-DE", { month: "long" }).toUpperCase()
  const year = d.getFullYear()
  const time = d.toLocaleTimeString("de-DE", {
    hour: "2-digit",
    minute: "2-digit",
  })
  return `${day}. ${month} ${year} · ${time}`
}

export function activityIcon(objectType: string) {
  switch (objectType) {
    case "customer":
    case "contact":
      return UserIcon
    case "invoice":
    case "quote":
    case "recurring_invoice":
      return FileTextIcon
    case "article":
    case "warehouse":
      return PackageIcon
    case "expense":
      return ReceiptIcon
    case "bank_transaction":
    case "payment_account":
      return LandmarkIcon
    default:
      return FileTextIcon
  }
}
