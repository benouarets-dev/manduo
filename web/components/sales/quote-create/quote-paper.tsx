"use client"

import type * as React from "react"

import { A4SheetPreview } from "@/components/billing/a4-sheet-preview"
import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import {
  PaperPositionRow,
  PaperPositionTable,
} from "@/components/documents/position-list"
import { RichPaperEditor } from "@/components/documents/rich-paper-editor"
import {
  paginateDocumentRows,
  paperInputClass,
} from "@/components/documents/studio-controls"
import type { Article, BillingProfile, Branding } from "@/lib/api"
import { parseDecimal } from "@/lib/money"

import { QuotePaperTotals } from "./quote-paper-totals"
import type { ParsedQuoteRow } from "./quote-rows"

/** Unveränderte DIN-5008-A4-Vorschau des Angebots, auf Folgeseiten verteilt. */
export function QuotePaper({
  branding,
  profile,
  senderLine,
  metaRows,
  showLogo,
  showFoldMarks,
  showEnvelopeWindow,
  onEnvelopeWindowChange,
  selectedCustomer,
  displayNumber,
  title,
  onTitleChange,
  intro,
  onIntroChange,
  onIntroEditorElement,
  onIntroFocus,
  parsedRows,
  articles,
  onAddArticle,
  onEditPosition,
  onRemovePosition,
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
  displayNumber: string
  title: string
  onTitleChange: (value: string) => void
  intro: string
  onIntroChange: (value: string) => void
  onIntroEditorElement: (el: HTMLDivElement | null) => void
  onIntroFocus: () => void
  parsedRows: ParsedQuoteRow[]
  articles: Article[]
  onAddArticle: (article: Article) => void
  onEditPosition: (idx: number) => void
  onRemovePosition: (idx: number) => void
  totals: React.ComponentProps<typeof QuotePaperTotals>
}) {
  const introPlain = intro
    .replace(/<\/(p|div|li|br)>/gi, "\n")
    .replace(/<[^>]+>/g, "")
  const introExtraLines = Math.max(
    0,
    introPlain
      .split("\n")
      .reduce((acc, l) => acc + Math.max(1, Math.ceil(l.length / 84)), 0) - 2
  )
  const quotePages = paginateDocumentRows(
    parsedRows,
    (row) =>
      2 +
      (row.optional ? 1 : 0) +
      (row.lineDiscount > 0 ? 1 : 0) +
      Math.max(0, Math.ceil(row.description.length / 44) - 1),
    Math.max(6, 15 - introExtraLines),
    28,
    6 + (totals.discountCents > 0 ? 2 : 0) + (totals.isSmallBusiness ? 1 : 0)
  )
  const lastRowPageIdx = quotePages.reduce(
    (acc, slice, idx) => (slice.rows.length > 0 ? idx : acc),
    0
  )

  return (
    <div className="flex flex-col gap-6">
      {quotePages.map((slice, pageIdx) => (
        <A4SheetPreview
          key={`quote-page-${pageIdx}`}
          branding={branding}
          profile={profile}
          senderLine={senderLine}
          metaRows={metaRows}
          showLogo={showLogo}
          showFoldMarksOverride={showFoldMarks}
          showEnvelopeWindowOverride={showEnvelopeWindow}
          onEnvelopeWindowChange={onEnvelopeWindowChange}
          pageNumber={pageIdx + 1}
          totalPages={quotePages.length}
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
                Angebot Nr. {displayNumber}
              </h3>

              {title.trim() && (
                <input
                  type="text"
                  aria-label="Angebotstitel direkt bearbeiten"
                  value={title}
                  onChange={(e) => onTitleChange(e.target.value)}
                  className={`${paperInputClass} mt-2 text-[13px] font-semibold text-slate-900`}
                />
              )}

              <div onFocus={onIntroFocus}>
                <RichPaperEditor
                  onEditorElement={onIntroEditorElement}
                  ariaLabel="Einleitungstext direkt bearbeiten"
                  value={intro}
                  onChange={onIntroChange}
                  placeholder="Sehr geehrte Damen und Herren, vielen Dank für Ihre Anfrage. Gerne unterbreiten wir Ihnen folgendes Angebot:"
                  className="mt-2.5 text-[12px] leading-[1.5] text-slate-800"
                />
              </div>
            </>
          )}

          {(pageIdx === 0 || slice.rows.length > 0) && (
            <PaperPositionTable
              className={pageIdx === 0 ? "mt-5" : ""}
              showEmptyHint={parsedRows.length === 0 && pageIdx === 0}
              showArticlePicker={pageIdx === lastRowPageIdx}
              articles={articles}
              onAddArticle={onAddArticle}
            >
              {slice.rows.map(({ item: row, globalIndex: idx }) => (
                <PaperPositionRow
                  key={`${row.articleId}-${idx}`}
                  idx={idx}
                  title={row.itemTitle}
                  description={row.itemDesc}
                  qtyMilli={Math.max(
                    0,
                    parseDecimal(row.quantity || "0", 3) ?? 0
                  )}
                  unit={row.unit}
                  priceCents={row.priceCents}
                  lineNet={row.lineNet}
                  discountCents={row.lineDiscount}
                  discountBasisPoints={
                    row.discountMode === "percent"
                      ? (parseDecimal(row.discountValue, 2) ?? undefined)
                      : undefined
                  }
                  optional={row.optional}
                  onEdit={onEditPosition}
                  onRemove={onRemovePosition}
                />
              ))}
            </PaperPositionTable>
          )}

          {slice.showTotals && <QuotePaperTotals {...totals} />}
        </A4SheetPreview>
      ))}
    </div>
  )
}
