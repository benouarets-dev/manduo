import type {
  ReportingMetric,
  ReportingPanel,
  ReportingRange,
  ReportingResult,
  ReportingVisualization,
} from "@/lib/api"
import { formatCents } from "@/lib/money"

export const rangeLabels: Record<ReportingRange, string> = {
  "7d": "Letzte 7 Tage",
  "30d": "Letzte 30 Tage",
  "90d": "Letzte 90 Tage",
  "6m": "Letzte 6 Monate",
  "12m": "Letzte 12 Monate",
  ytd: "Laufendes Jahr",
  last_year: "Vorjahr",
}

export const visualizationLabels: Record<ReportingVisualization, string> = {
  stat: "Kennzahl",
  line: "Linie",
  bar: "Balken",
  pie: "Ring",
  table: "Tabelle",
}

/** Darstellungen je Ergebnisform; die API prüft dieselbe Zuordnung. */
export const visualizationsFor: Record<
  ReportingMetric["kind"],
  ReportingVisualization[]
> = {
  series: ["line", "bar", "stat", "table"],
  categories: ["bar", "pie", "table", "stat"],
  value: ["stat", "table"],
}

/** Vorschlag für eine neue Karte passend zur Kennzahl. */
export function defaultPanel(metric: ReportingMetric): ReportingPanel {
  const visualization = visualizationsFor[metric.kind][0]
  return {
    id: crypto.randomUUID(),
    title: "",
    metric: metric.id,
    visualization,
    range: "",
    width: visualization === "stat" ? 3 : 6,
    height: visualization === "stat" ? 1 : 2,
  }
}

const count = new Intl.NumberFormat("de-DE")
const compact = new Intl.NumberFormat("de-DE", {
  notation: "compact",
  maximumFractionDigits: 1,
})

export function formatValue(unit: ReportingResult["unit"], value: number) {
  switch (unit) {
    case "cents":
      return formatCents(value)
    case "minutes":
      return `${count.format(Math.round((value / 60) * 10) / 10)} Std.`
    default:
      return count.format(value)
  }
}

/** Kurze Achsenbeschriftung, damit lange Beträge die Achse nicht sprengen. */
export function formatAxis(unit: ReportingResult["unit"], value: number) {
  switch (unit) {
    case "cents":
      return `${compact.format(value / 100)} €`
    case "minutes":
      return `${compact.format(value / 60)} h`
    default:
      return compact.format(value)
  }
}

const month = new Intl.DateTimeFormat("de-DE", {
  month: "short",
  year: "2-digit",
  timeZone: "UTC",
})
const day = new Intl.DateTimeFormat("de-DE", {
  day: "2-digit",
  month: "2-digit",
  timeZone: "UTC",
})

/** Beschriftung eines Zeitabschnitts; Schlüssel ist das ISO-Datum des Abschnittsbeginns. */
export function formatBucket(
  key: string,
  granularity: ReportingResult["granularity"]
) {
  const date = new Date(`${key}T00:00:00Z`)
  if (Number.isNaN(date.getTime())) return key
  if (granularity === "month") return month.format(date)
  if (granularity === "week") return `ab ${day.format(date)}`
  return day.format(date)
}

/** Kategorische Farben; Reihenfolge bleibt stabil, damit Farben nicht springen. */
export const palette = [
  "var(--chart-1)",
  "var(--chart-4)",
  "var(--chart-2)",
  "var(--chart-3)",
  "var(--chart-5)",
]
export const otherColor = "var(--muted-foreground)"
