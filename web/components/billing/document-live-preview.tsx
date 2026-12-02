"use client"

import { AlertTriangleIcon, FileTextIcon, InfoIcon } from "lucide-react"

import { A4SheetPreview } from "@/components/billing/a4-sheet-preview"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import type { BillingProfile, Branding, TaxSettings } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { smallBusinessTaxNote } from "@/lib/tax-display"
import { splitItemTitleAndDescription } from "@/lib/item-description"
import { formatCents, formatQuantity, parseDecimal } from "@/lib/money"

export type PreviewCustomer = {
  id: string
  name: string
  primaryContact?: string
  kind?: string
  street?: string
  postalCode?: string
  city?: string
  vatId?: string
}

type PreviewItem = {
  description: string
  subtext?: string
  quantity: string
  unit: string
  price: string
  taxRate: number
  optional?: boolean
}

export type PreviewTaxRegime =
  "standard" | "small_business" | "reverse_charge" | "eu_b2b"

const kindLabels: Record<
  "quote" | "invoice" | "advance" | "partial",
  { heading: string; badge: string }
> = {
  quote: { heading: "Angebot", badge: "Entwurf · Live-Vorschau" },
  invoice: { heading: "Rechnung", badge: "Live-Vorschau" },
  advance: { heading: "Abschlagsrechnung", badge: "Live-Vorschau" },
  partial: { heading: "Teilrechnung", badge: "Live-Vorschau" },
}

function divRound(n: bigint, d: bigint) {
  return (n + d / 2n) / d
}

/**
 * Maßstabsgetreue DIN-5008-A4-Live-Vorschau für Angebote, Rechnungen, Abschlags- & Teilrechnungen.
 * Berechnet Positionen, Umsatzsteueraufschlüsselung und prüft live die § 19 UStG-Grenzen.
 */
export function DocumentLivePreview({
  kind,
  branding,
  profile,
  taxSettings,
  customer,
  title,
  number,
  date,
  dueDate,
  validUntil,
  serviceDate,
  advanceReceivedOn,
  billing,
  intro,
  ourRef,
  taxRegime,
  items,
}: {
  kind: "quote" | "invoice" | "advance" | "partial"
  branding?: Branding | null
  profile?: BillingProfile | null
  taxSettings?: TaxSettings | null
  customer?: PreviewCustomer | null
  title: string
  number?: string | null
  date?: string
  dueDate?: string
  validUntil?: string
  serviceDate?: string
  advanceReceivedOn?: string
  billing?: "fixed" | "hourly"
  intro?: string
  ourRef?: string | null
  taxRegime: PreviewTaxRegime
  items: PreviewItem[]
}) {
  const effectiveProfile = profile ?? taxSettings?.profile ?? null
  const sbStatus = taxSettings?.smallBusinessStatus ?? null

  const parsed = items.map((item) => {
    const quantityMilli = parseDecimal(item.quantity || "0", 3) ?? 0
    const priceCents = parseDecimal(item.price || "0", 2) ?? 0
    const lineNet = Number(
      divRound(
        BigInt(Math.max(0, quantityMilli)) * BigInt(Math.max(0, priceCents)),
        1000n
      )
    )
    return { ...item, quantityMilli, priceCents, lineNet }
  })

  const totalNet = parsed.reduce(
    (acc, item) => (item.optional ? acc : acc + item.lineNet),
    0
  )

  const isProfileSmallBusiness =
    taxSettings?.taxRegime === "small_business" ||
    taxRegime === "small_business"
  const projectedCurrentNet = (sbStatus?.currentYearNetCents ?? 0) + totalNet
  const wouldExceedCurrent =
    isProfileSmallBusiness &&
    sbStatus !== null &&
    projectedCurrentNet > sbStatus.currentYearLimitCents
  const wouldExceedPrior =
    isProfileSmallBusiness && sbStatus !== null && sbStatus.priorYearExceeded
  const willAutoSwitch =
    kind !== "quote" && (wouldExceedCurrent || wouldExceedPrior)
  const quoteWarnsThreshold =
    kind === "quote" && (wouldExceedCurrent || wouldExceedPrior)

  const displayRegime: PreviewTaxRegime = willAutoSwitch
    ? "standard"
    : taxRegime
  const fallbackStandardRate =
    taxSettings?.defaultVatRate && taxSettings.defaultVatRate > 0
      ? taxSettings.defaultVatRate
      : 1900

  const rateTotals = new Map<number, number>()
  const renderedRows = parsed.map((item) => {
    let rate = item.taxRate
    if (displayRegime !== "standard") {
      rate = 0
    } else if (willAutoSwitch && rate === 0) {
      rate = fallbackStandardRate
    }
    if (!item.optional) {
      rateTotals.set(rate, (rateTotals.get(rate) ?? 0) + item.lineNet)
    }
    return { ...item, effectiveTaxRate: rate }
  })

  let totalTax = 0
  const taxBreakdown: { rate: number; baseCents: number; taxCents: number }[] =
    []
  for (const [rate, baseCents] of Array.from(rateTotals.entries()).sort(
    (a, b) => b[0] - a[0]
  )) {
    const taxCents = Number(divRound(BigInt(baseCents) * BigInt(rate), 10_000n))
    totalTax += taxCents
    if (rate > 0) {
      taxBreakdown.push({ rate, baseCents, taxCents })
    }
  }
  const totalGross = totalNet + totalTax

  const meta = kindLabels[kind]
  const displayDate = date
    ? formatDate(date)
    : new Intl.DateTimeFormat("de-DE").format(new Date())

  const legalNote =
    displayRegime === "small_business"
      ? smallBusinessTaxNote
      : displayRegime === "reverse_charge"
        ? "Steuerschuldnerschaft des Leistungsempfängers gemäß § 13b UStG (Reverse Charge)."
        : displayRegime === "eu_b2b"
          ? "Steuerfreie innergemeinschaftliche Leistung (EU-B2B, Reverse Charge)."
          : null

  const metaRows: { label: string; value: string }[] = [
    {
      label: kind === "quote" ? "Angebots-Nr." : "Rechnungs-Nr.",
      value: number || "Entwurf",
    },
    {
      label: kind === "quote" ? "Angebotsdatum" : "Rechnungsdatum",
      value: displayDate,
    },
  ]
  if (serviceDate) {
    metaRows.push({ label: "Lieferdatum", value: formatDate(serviceDate) })
  }
  if (advanceReceivedOn) {
    metaRows.push({
      label: "Vereinnahmt am",
      value: formatDate(advanceReceivedOn),
    })
  }
  if (validUntil) {
    metaRows.push({ label: "Gültig bis", value: formatDate(validUntil) })
  }
  if (dueDate) {
    metaRows.push({ label: "Fällig am", value: formatDate(dueDate) })
  }
  if (billing) {
    metaRows.push({
      label: "Abrechnung",
      value: billing === "hourly" ? "Stundenabrechnung" : "Festpreis",
    })
  }
  if (effectiveProfile?.contact) {
    metaRows.push({
      label: "Ihr Ansprechpartner",
      value: effectiveProfile.contact,
    })
  }
  if (ourRef) {
    metaRows.push({
      label: "Unser Zeichen",
      value: ourRef,
    })
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
          <FileTextIcon className="size-3.5" />
          <span>Dokumentenvorschau</span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge variant="outline">{meta.badge}</Badge>
          {displayRegime === "small_business" && (
            <Badge variant="secondary">§ 19 UStG</Badge>
          )}
          {displayRegime === "reverse_charge" && (
            <Badge variant="secondary">§ 13b UStG</Badge>
          )}
          {displayRegime === "eu_b2b" && (
            <Badge variant="secondary">EU-B2B</Badge>
          )}
        </div>
      </div>

      {willAutoSwitch && sbStatus && (
        <Alert variant="destructive">
          <AlertTriangleIcon className="size-4" />
          <AlertTitle>
            § 19 UStG-Grenze überschritten – automatische Umstellung
          </AlertTitle>
          <AlertDescription>
            Mit diesem Beleg ({formatCents(totalNet)} netto) erreicht der
            Jahresumsatz {formatCents(projectedCurrentNet)} und überschreitet
            die gesetzliche Grenze von{" "}
            {formatCents(sbStatus.currentYearLimitCents)}. Beim Ausstellen wird
            das Rechnungsprofil automatisch auf{" "}
            <strong>Regelbesteuerung</strong> umgestellt und bereits diese
            Rechnung mit{" "}
            <strong>{fallbackStandardRate / 100} % Umsatzsteuer</strong>{" "}
            erstellt (§ 19 Abs. 1 UStG).
          </AlertDescription>
        </Alert>
      )}

      {quoteWarnsThreshold && sbStatus && (
        <Alert>
          <InfoIcon className="size-4" />
          <AlertTitle>Hinweis zur § 19 UStG-Umsatzgrenze</AlertTitle>
          <AlertDescription>
            Ein späterer Rechnungsbetrag über {formatCents(totalNet)} netto
            würde den Jahresumsatz auf {formatCents(projectedCurrentNet)} heben
            und die gesetzliche Grenze von{" "}
            {formatCents(sbStatus.currentYearLimitCents)} überschreiten. Bei
            Rechnungsstellung erfolgt automatisch die Umstellung auf
            Regelbesteuerung.
          </AlertDescription>
        </Alert>
      )}

      <A4SheetPreview
        branding={branding}
        profile={effectiveProfile}
        metaRows={metaRows}
        recipient={
          <>
            <p className="font-medium">
              {customer?.name || "Empfänger auswählen …"}
            </p>
            {customer?.primaryContact && <p>{customer.primaryContact}</p>}
            {customer?.street && <p>{customer.street}</p>}
            {(customer?.postalCode || customer?.city) && (
              <p>
                {[customer.postalCode, customer.city].filter(Boolean).join(" ")}
              </p>
            )}
            <p>Deutschland</p>
            {customer?.vatId && (
              <p className="mt-1 text-[10.5px] text-slate-500">
                USt-IdNr.: {customer.vatId}
              </p>
            )}
          </>
        }
      >
        <div>
          <h4 className="text-[19px] font-bold tracking-tight text-slate-900">
            {meta.heading}
            {number
              ? ` Nr. ${number}`
              : title.trim()
                ? ` · ${title.trim()}`
                : ""}
          </h4>
          {number && title.trim() && (
            <p className="mt-1 text-[13px] font-medium text-slate-700">
              {title.trim()}
            </p>
          )}
        </div>

        {intro && intro.trim() !== "" ? (
          <p className="mt-4 whitespace-pre-wrap text-slate-800">{intro}</p>
        ) : (
          <p className="mt-4 text-slate-800">
            Sehr geehrte Damen und Herren,
            <br />
            <br />
            {kind === "quote"
              ? "vielen Dank für Ihre Anfrage. Gerne unterbreiten wir Ihnen folgendes Angebot:"
              : "vielen Dank für Ihren Auftrag und das damit verbundene Vertrauen! Hiermit stelle ich Ihnen die folgenden Leistungen in Rechnung:"}
          </p>
        )}

        <table className="mt-6 w-full border-collapse text-[11.5px]">
          <thead>
            <tr className="border-b border-slate-700 text-left font-semibold text-slate-800">
              <th className="py-2 pr-3">Beschreibung</th>
              <th className="w-[100px] py-2 pr-3 text-right">Menge</th>
              <th className="w-[105px] py-2 pr-3 text-right">Einzelpreis</th>
              <th className="w-[110px] py-2 text-right">Gesamtpreis</th>
            </tr>
          </thead>
          <tbody className="border-b border-slate-700">
            {renderedRows.map((row, index) => {
              const split = splitItemTitleAndDescription(row.description)
              const combinedSubtext = [split.description, row.subtext?.trim()]
                .filter(Boolean)
                .join("\n")
              return (
                <tr
                  key={index}
                  className={row.optional ? "text-slate-500 italic" : undefined}
                >
                  <td className="py-2.5 pr-3 align-top">
                    <div className="font-bold whitespace-pre-wrap text-slate-900">
                      <span className="mr-2 font-bold">{index + 1}.</span>
                      {split.title || `Position ${index + 1} …`}
                    </div>
                    {combinedSubtext !== "" && (
                      <div className="mt-1 pl-5 text-[10.5px] leading-[1.45] whitespace-pre-wrap text-slate-600">
                        {combinedSubtext}
                      </div>
                    )}
                    {row.optional && (
                      <div className="mt-1 pl-5 text-[10px] text-slate-400">
                        Optional · nicht in der Summe enthalten
                      </div>
                    )}
                  </td>
                  <td className="py-2.5 pr-3 text-right align-top whitespace-nowrap tabular-nums">
                    {formatQuantity(row.quantityMilli)}{" "}
                    {row.unit.trim() || "Stk"}
                  </td>
                  <td className="py-2.5 pr-3 text-right align-top whitespace-nowrap tabular-nums">
                    {formatCents(row.priceCents)}
                  </td>
                  <td className="py-2.5 text-right align-top whitespace-nowrap tabular-nums">
                    {formatCents(row.lineNet)}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>

        <div className="mt-4 ml-auto flex w-[310px] flex-col gap-1 text-[12px]">
          <div className="flex justify-between">
            <span>Gesamtbetrag netto</span>
            <span className="tabular-nums">{formatCents(totalNet)}</span>
          </div>
          {displayRegime === "standard" ? (
            taxBreakdown.length > 0 ? (
              taxBreakdown.map((entry) => (
                <div key={entry.rate} className="flex justify-between">
                  <span>
                    Umsatzsteuer {entry.rate / 100} % (auf{" "}
                    {formatCents(entry.baseCents)})
                  </span>
                  <span className="tabular-nums">
                    {formatCents(entry.taxCents)}
                  </span>
                </div>
              ))
            ) : (
              <div className="flex justify-between">
                <span>Umsatzsteuer (0 %)</span>
                <span className="tabular-nums">{formatCents(0)}</span>
              </div>
            )
          ) : (
            legalNote && (
              <p className="text-[11px] text-slate-700">{legalNote}</p>
            )
          )}
          <div className="mt-1 flex justify-between border-t border-slate-700 pt-1.5 text-[13px] font-bold">
            <span>Gesamtbetrag brutto</span>
            <span className="tabular-nums">{formatCents(totalGross)}</span>
          </div>
        </div>

        <div className="mt-7 text-[12px] text-slate-800">
          {kind !== "quote" && (
            <p>
              Bitte überweisen Sie den Rechnungsbetrag unter Angabe der
              Rechnungsnummer auf das unten angegebene Konto.
              {dueDate
                ? ` Der Rechnungsbetrag ist bis zum ${formatDate(dueDate)} fällig.`
                : ""}
            </p>
          )}
          <p className="mt-5">
            Mit freundlichen Grüßen
            {effectiveProfile?.contact ? (
              <>
                <br />
                {effectiveProfile.contact}
              </>
            ) : null}
          </p>
        </div>
      </A4SheetPreview>
    </div>
  )
}
