"use client"

import type * as React from "react"

import { A4SheetPreview } from "@/components/billing/a4-sheet-preview"
import type {
  PreviewCustomer,
  PreviewTaxRegime,
} from "@/components/billing/document-live-preview"
import {
  PaperPositionRow,
  PaperPositionTable,
  type PositionDrag,
} from "@/components/documents/position-list"
import {
  paginateDocumentRows,
  paperInputClass,
} from "@/components/documents/studio-controls"
import type { Article, BillingProfile, Branding } from "@/lib/api"

import type { CreatableInvoiceType } from "./invoice-meta"
import { InvoicePaperTotals } from "./invoice-paper-totals"
import type { ParsedInvoiceRow } from "./invoice-rows"

/** Referenzgetreue DIN-5008-A4-Vorschau der Rechnung, auf Folgeseiten verteilt. */
export function InvoicePaper({
  branding,
  profile,
  senderLine,
  metaRows,
  showLogo,
  showFoldMarks,
  showEnvelopeWindow,
  onEnvelopeWindowChange,
  selectedCustomer,
  heading,
  displayNumber,
  title,
  onTitleChange,
  invoiceType,
  parsedRows,
  articles,
  onAddArticle,
  drag,
  onEditPosition,
  onRemovePosition,
  effectiveRegime,
  totals,
}: {
  branding?: Branding | null
  profile: BillingProfile | null
  senderLine: string
  metaRows: { label: string; value: React.ReactNode }[]
  showLogo: boolean
  showFoldMarks: boolean
  showEnvelopeWindow: boolean
  onEnvelopeWindowChange: (next: boolean) => void
  selectedCustomer: PreviewCustomer | null
  heading: string
  displayNumber: string
  title: string
  onTitleChange: (value: string) => void
  invoiceType: CreatableInvoiceType
  parsedRows: ParsedInvoiceRow[]
  articles: Article[]
  onAddArticle: (article: Article) => void
  drag: PositionDrag
  onEditPosition: (idx: number) => void
  onRemovePosition: (idx: number) => void
  effectiveRegime: PreviewTaxRegime
  totals: Omit<React.ComponentProps<typeof InvoicePaperTotals>, "invoiceType">
}) {
  const invoicePages = paginateDocumentRows(
    parsedRows,
    (row) =>
      2 +
      (row.discountCents > 0 ? 1 : 0) +
      (row.subtext ? row.subtext.split("\n").length : 0),
    15,
    28,
    7 +
      (totals.invoiceDiscountCents > 0 ? 2 : 0) +
      (effectiveRegime === "small_business" ? 1 : 0)
  )
  const lastRowPageIdx = invoicePages.reduce(
    (acc, slice, idx) => (slice.rows.length > 0 ? idx : acc),
    0
  )

  return (
    <div className="flex flex-col gap-6">
      {invoicePages.map((slice, pageIdx) => (
        <A4SheetPreview
          key={`inv-page-${pageIdx}`}
          branding={branding}
          profile={profile}
          senderLine={senderLine}
          metaRows={metaRows}
          showLogo={showLogo}
          showFoldMarksOverride={showFoldMarks}
          showEnvelopeWindowOverride={showEnvelopeWindow}
          onEnvelopeWindowChange={onEnvelopeWindowChange}
          pageNumber={pageIdx + 1}
          totalPages={invoicePages.length}
          continuation={pageIdx > 0}
          recipient={
            selectedCustomer ? (
              <>
                <p className="font-medium">{selectedCustomer.name}</p>
                {selectedCustomer.primaryContact && (
                  <p>{selectedCustomer.primaryContact}</p>
                )}
                {selectedCustomer.street && <p>{selectedCustomer.street}</p>}
                {(selectedCustomer.postalCode || selectedCustomer.city) && (
                  <p>
                    {[selectedCustomer.postalCode, selectedCustomer.city]
                      .filter(Boolean)
                      .join(" ")}
                  </p>
                )}
                <p>Deutschland</p>
              </>
            ) : (
              <p className="text-slate-500">Kunde links auswählen …</p>
            )
          }
        >
          {pageIdx === 0 && (
            <>
              <h3 className="text-[19px] font-bold tracking-tight">
                {heading} Nr. {displayNumber}
              </h3>

              {title.trim() !== "" && (
                <input
                  type="text"
                  aria-label="Rechnungstitel direkt bearbeiten"
                  value={title}
                  onChange={(e) => onTitleChange(e.target.value)}
                  className={`${paperInputClass} mt-2 text-[13px] font-semibold text-slate-900`}
                />
              )}

              <p className="mt-4 text-[12px] text-slate-800">
                Sehr geehrte Damen und Herren,
                <br />
                <br />
                {invoiceType === "credit_note"
                  ? "nachfolgend erhalten Sie den Korrekturbeleg zu den aufgeführten Leistungen:"
                  : invoiceType === "advance"
                    ? "vielen Dank für Ihren Auftrag! Vereinbarungsgemäß berechnen wir Ihnen folgenden Abschlag:"
                    : invoiceType === "installment"
                      ? "vielen Dank für Ihren Auftrag! Vereinbarungsgemäß berechnen wir Ihnen folgende Rate:"
                      : invoiceType === "final"
                        ? "vielen Dank für Ihren Auftrag! Hiermit erhalten Sie unsere Schlussrechnung über die erbrachten Leistungen:"
                        : "vielen Dank für Ihren Auftrag und das damit verbundene Vertrauen! Hiermit stelle ich Ihnen die folgenden Leistungen in Rechnung:"}
              </p>
            </>
          )}

          {/* Referenzgetreue DIN-5008-Positionstabelle mit bündiger Nummern-Spalte, EUR & Rabatt */}
          {(pageIdx === 0 || slice.rows.length > 0) && (
            <PaperPositionTable
              className={pageIdx === 0 ? "mt-6" : ""}
              showEmptyHint={parsedRows.length === 0 && pageIdx === 0}
              showArticlePicker={pageIdx === lastRowPageIdx}
              articles={articles}
              onAddArticle={onAddArticle}
            >
              {slice.rows.map(({ item: row, globalIndex: idx }) => (
                <PaperPositionRow
                  key={row.rowKey}
                  idx={idx}
                  title={row.firstLine}
                  description={row.subtext}
                  qtyMilli={row.qtyMilli}
                  unit={row.unit}
                  priceCents={row.priceCents}
                  lineNet={row.lineNet}
                  discountCents={row.discountCents}
                  discountBasisPoints={row.discountPercent}
                  quantityNoWrap
                  drag={drag}
                  onEdit={onEditPosition}
                  onRemove={onRemovePosition}
                />
              ))}
            </PaperPositionTable>
          )}

          {slice.showTotals && (
            <InvoicePaperTotals invoiceType={invoiceType} {...totals} />
          )}
        </A4SheetPreview>
      ))}
    </div>
  )
}
