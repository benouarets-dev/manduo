"use client"

import {
  formatEUR,
  paperInputClass,
} from "@/components/documents/studio-controls"
import { formatDate } from "@/lib/dates"

import type { CreatableInvoiceType } from "./invoice-meta"
import type { TaxBreakdownEntry } from "./invoice-rows"

/** Summenblock, Zahlungshinweise und Grußformel am Ende der letzten Rechnungsseite. */
export function InvoicePaperTotals({
  invoiceType,
  subtotal,
  invoiceDiscountCents,
  totalNet,
  taxBreakdown,
  legalNote,
  totalGross,
  deductedAdvancesGross,
  paymentTerms,
  onPaymentTermsChange,
  dueDate,
  senderName,
}: {
  invoiceType: CreatableInvoiceType
  subtotal: number
  invoiceDiscountCents: number
  totalNet: number
  taxBreakdown: TaxBreakdownEntry[]
  legalNote: string | null
  totalGross: number
  deductedAdvancesGross: number
  paymentTerms: string
  onPaymentTermsChange: (value: string) => void
  dueDate: string
  senderName: string
}) {
  return (
    <div className="mt-4 flex flex-col gap-1.5 text-[12px] text-slate-900">
      {invoiceDiscountCents > 0 && (
        <>
          <div className="flex justify-between">
            <span>Zwischensumme netto</span>
            <span className="tabular-nums">{formatEUR(subtotal)}</span>
          </div>
          <div className="flex justify-between font-medium">
            <span>Rechnungsrabatt (netto)</span>
            <span className="tabular-nums">
              {formatEUR(-invoiceDiscountCents)}
            </span>
          </div>
        </>
      )}
      <div className="flex justify-between">
        <span>Gesamtbetrag netto</span>
        <span className="tabular-nums">{formatEUR(totalNet)}</span>
      </div>
      {taxBreakdown.map((t) => (
        <div key={t.rate} className="flex justify-between">
          <span>
            Umsatzsteuer {t.rate / 100} % (Basis {formatEUR(t.baseCents)})
          </span>
          <span className="tabular-nums">{formatEUR(t.taxCents)}</span>
        </div>
      ))}
      {legalNote && <p className="text-[11.5px]">{legalNote}</p>}
      <div className="flex justify-between">
        <span>Gesamtbetrag brutto</span>
        <span className="font-bold tabular-nums">{formatEUR(totalGross)}</span>
      </div>
      {invoiceType === "final" && deductedAdvancesGross > 0 && (
        <>
          <div className="flex justify-between">
            <span>Abzüglich erhaltener Abschläge</span>
            <span className="tabular-nums">
              −{formatEUR(deductedAdvancesGross)}
            </span>
          </div>
          <div className="flex justify-between">
            <span>Restzahlbetrag</span>
            <span className="font-bold tabular-nums">
              {formatEUR(Math.max(0, totalGross - deductedAdvancesGross))}
            </span>
          </div>
        </>
      )}

      {invoiceType !== "credit_note" && (
        <div className="mt-6 flex flex-col gap-3.5 text-[11.5px] leading-[1.5] text-slate-900">
          <input
            type="text"
            aria-label="Zahlungsbedingungen direkt bearbeiten"
            value={paymentTerms}
            onChange={(e) => onPaymentTermsChange(e.target.value)}
            placeholder="Zahlungsbedingungen: Zahlung innerhalb von 14 Tagen ab Rechnungseingang ohne Abzüge."
            className={`${paperInputClass} text-[11.5px] text-slate-900`}
          />
          <div>
            <p>
              Bitte überweisen Sie den Rechnungsbetrag unter Angabe der
              Rechnungsnummer auf das unten angegebene Konto.
            </p>
            {dueDate && (
              <p>
                Der Rechnungsbetrag ist bis zum {formatDate(dueDate)} fällig.
              </p>
            )}
          </div>
        </div>
      )}

      <div className="mt-4 text-[11.5px] leading-[1.5] text-slate-900">
        <p>Mit freundlichen Grüßen</p>
        {senderName && <p>{senderName}</p>}
      </div>
    </div>
  )
}
