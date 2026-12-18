import type { StudioInfoTopic } from "@/components/documents/document-studio-dialog"

export type CreatableInvoiceType =
  "invoice" | "advance" | "partial" | "installment" | "final" | "credit_note"

export const INVOICE_TYPE_META: Record<
  CreatableInvoiceType,
  {
    label: string
    heading: string
    description: string
    supportsDraft: boolean
  }
> = {
  invoice: {
    label: "Standardrechnung",
    heading: "Rechnung",
    description: "Reguläre Rechnung für Leistungen und Artikel",
    supportsDraft: true,
  },
  advance: {
    label: "Abschlagsrechnung",
    heading: "Abschlagsrechnung",
    description: "Anzahlung / Abschlag vor Endabnahme",
    supportsDraft: true,
  },
  partial: {
    label: "Teilrechnung",
    heading: "Teilrechnung",
    description: "Abrechnung einer abgeschlossenen Teilleistung",
    supportsDraft: true,
  },
  installment: {
    label: "Ratenrechnung",
    heading: "Ratenrechnung",
    description: "Planmäßige Teilrate / Ratenzahlung",
    supportsDraft: true,
  },
  final: {
    label: "Schlussrechnung",
    heading: "Schlussrechnung",
    description: "Endabrechnung mit Anrechnung bisheriger Abschläge",
    supportsDraft: false,
  },
  credit_note: {
    label: "Gutschrift",
    heading: "Gutschrift",
    description: "Rechnungskorrektur mit eigenem Nummernkreis (GS)",
    supportsDraft: false,
  },
}

export function addDaysISO(iso: string, days: number): string {
  const parts = iso.split("-").map(Number)
  if (parts.length !== 3 || parts.some((n) => Number.isNaN(n))) return iso
  const d = new Date(Date.UTC(parts[0], parts[1] - 1, parts[2] + days))
  const y = d.getUTCFullYear()
  const m = String(d.getUTCMonth() + 1).padStart(2, "0")
  const day = String(d.getUTCDate()).padStart(2, "0")
  return `${y}-${m}-${day}`
}

export function diffDaysISO(fromISO: string, toISO: string): number | null {
  const a = fromISO.split("-").map(Number)
  const b = toISO.split("-").map(Number)
  if (
    a.length !== 3 ||
    b.length !== 3 ||
    a.some((n) => Number.isNaN(n)) ||
    b.some((n) => Number.isNaN(n))
  ) {
    return null
  }
  const fromMs = Date.UTC(a[0], a[1] - 1, a[2])
  const toMs = Date.UTC(b[0], b[1] - 1, b[2])
  return Math.round((toMs - fromMs) / 86_400_000)
}

export const PAYMENT_TERM_PRESETS = [
  { days: 0, label: "Sofort" },
  { days: 7, label: "7 Tage" },
  { days: 14, label: "14 Tage" },
  { days: 30, label: "30 Tage" },
  { days: 60, label: "60 Tage" },
] as const

export function paymentTermsTextForDays(days: number): string {
  if (days <= 0) {
    return "Zahlungsbedingungen: Zahlung sofort nach Rechnungseingang ohne Abzüge."
  }
  if (days === 1) {
    return "Zahlungsbedingungen: Zahlung innerhalb von 1 Tag ab Rechnungseingang ohne Abzüge."
  }
  return `Zahlungsbedingungen: Zahlung innerhalb von ${days} Tagen ab Rechnungseingang ohne Abzüge.`
}

export function isAutoPaymentTermsText(text: string): boolean {
  const trimmed = text.trim()
  if (!trimmed) return true
  return /^Zahlungsbedingungen:\s*Zahlung (sofort nach Rechnungseingang|innerhalb von \d+ Tagen? ab Rechnungseingang) ohne Abzüge\.$/i.test(
    trimmed
  )
}

export const INVOICE_INFO_TOPICS: StudioInfoTopic[] = [
  {
    title: "Welche Rechnungsart brauche ich?",
    body: "Standardrechnung für normale Leistungen/Waren. Abschlagsrechnung für eine Anzahlung vor Fertigstellung. Teilrechnung für einen fertiggestellten Abschnitt. Ratenrechnung für vereinbarte Teilbeträge. Schlussrechnung rechnet am Ende bisherige Abschläge an. Gutschrift korrigiert Beträge zugunsten des Kunden.",
  },
  {
    title: "Entwurf vs. Direkt ausstellen",
    body: "Ein Entwurf ist nur für dich sichtbar, hat noch keine offizielle Rechnungsnummer und kann jederzeit geändert werden. Beim verbindlichen Ausstellen vergibt Manduo automatisch die nächste Rechnungsnummer, erzeugt das ZUGFeRD-PDF und sperrt die Rechnung rechtssicher gegen Änderungen.",
  },
  {
    title: "Ist ein Lieferdatum Pflicht?",
    body: "Nein, das Lieferdatum ist optional. Wenn du es leer lässt, wird kein Lieferdatum auf der Rechnung angedruckt. Trägst du ein Datum ein, erscheint es automatisch im rechten Kopfbereich.",
  },
  {
    title: "Wie verknüpfe ich eine Ratenvereinbarung?",
    body: "Du kannst eine unterschriebene Ratenvereinbarung des Kunden auswählen. Ohne Verknüpfung fragt Manduo vor dem Speichern oder Ausstellen nach deiner Bestätigung.",
  },
  {
    title: "Logo, Falzmarken & Fenster",
    body: "Über die Schalter in der Kopfzeile blendest du dein Firmenlogo, die Knick-Markierungen fürs Falten (DIN 5008) oder eine Hilfs-Box für das Sichtfenster eines Briefumschlags ein oder aus.",
  },
]
