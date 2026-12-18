"use client"

import { formatEUR } from "@/components/documents/studio-controls"
import { RichPaperEditor } from "@/components/documents/rich-paper-editor"
import { formatDate } from "@/lib/dates"
import { smallBusinessTaxNote } from "@/lib/tax-display"

import type { TaxBreakdownEntry } from "./quote-rows"

/** Summenblock, Gültigkeitshinweis, Fußtext und Grußformel am Ende der letzten Angebotsseite. */
export function QuotePaperTotals({
  subtotal,
  discountCents,
  totalNet,
  taxBreakdown,
  isSmallBusiness,
  totalGross,
  until,
  footer,
  onFooterChange,
  onFooterEditorElement,
  onFooterFocus,
  senderName,
}: {
  subtotal: number
  discountCents: number
  totalNet: number
  taxBreakdown: TaxBreakdownEntry[]
  isSmallBusiness: boolean
  totalGross: number
  until: string
  footer: string
  onFooterChange: (value: string) => void
  onFooterEditorElement: (el: HTMLDivElement | null) => void
  onFooterFocus: () => void
  senderName: string
}) {
  return (
    <div className="mt-4 flex flex-col gap-1.5 text-[12px] text-slate-900">
      {discountCents > 0 && (
        <>
          <div className="flex justify-between">
            <span>Zwischensumme netto</span>
            <span className="tabular-nums">{formatEUR(subtotal)}</span>
          </div>
          <div className="flex justify-between font-medium">
            <span>Angebotsrabatt (netto)</span>
            <span className="tabular-nums">{formatEUR(-discountCents)}</span>
          </div>
        </>
      )}
      <div className="flex justify-between">
        <span>Gesamtbetrag netto</span>
        <span className="tabular-nums">{formatEUR(totalNet)}</span>
      </div>
      {taxBreakdown.map((t) => (
        <div key={t.rate} className="flex justify-between">
          <span>Umsatzsteuer {t.rate / 100} %</span>
          <span className="tabular-nums">{formatEUR(t.taxCents)}</span>
        </div>
      ))}
      {isSmallBusiness && (
        <p className="text-[11.5px]">{smallBusinessTaxNote}</p>
      )}
      <div className="flex justify-between">
        <span>Gesamtbetrag brutto</span>
        <span className="font-bold tabular-nums">{formatEUR(totalGross)}</span>
      </div>
      <div className="mt-5 text-[11.5px] leading-[1.5] text-slate-900">
        <p>
          Dieses Angebot ist gültig bis zum {until ? formatDate(until) : "–"}.
        </p>
        <div onFocus={onFooterFocus}>
          <RichPaperEditor
            onEditorElement={onFooterEditorElement}
            ariaLabel="Fußtext direkt bearbeiten"
            value={footer}
            onChange={onFooterChange}
            placeholder="Optionaler Schlusstext (oder links aus Fuß-Textvorlage einfügen) …"
            className="mt-2.5 text-[11.5px] leading-[1.5] text-slate-800"
          />
        </div>
        <p className="mt-3">Mit freundlichen Grüßen</p>
        {senderName && <p>{senderName}</p>}
      </div>
    </div>
  )
}
