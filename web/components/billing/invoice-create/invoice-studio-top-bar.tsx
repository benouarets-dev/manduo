"use client"

import { StudioToolbarToggle } from "@/components/documents/document-studio-dialog"
import { OptionSelect } from "@/components/ui/option-select"

import { INVOICE_TYPE_META, type CreatableInvoiceType } from "./invoice-meta"

/** Kopfleiste des Rechnungs-Studios: Rechnungsart sowie Logo-, Falzmarken- und Fenster-Schalter. */
export function InvoiceStudioTopBar({
  invoiceType,
  onInvoiceTypeChange,
  isEdit,
  showLogo,
  onShowLogoChange,
  showFoldMarks,
  onShowFoldMarksChange,
  showEnvelopeWindow,
  onShowEnvelopeWindowChange,
}: {
  invoiceType: CreatableInvoiceType
  onInvoiceTypeChange: (next: CreatableInvoiceType) => void
  isEdit: boolean
  showLogo: boolean
  onShowLogoChange: (next: boolean) => void
  showFoldMarks: boolean
  onShowFoldMarksChange: (next: boolean) => void
  showEnvelopeWindow: boolean
  onShowEnvelopeWindowChange: (next: boolean) => void
}) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <OptionSelect
        aria-label="Rechnungsart wählen"
        value={invoiceType}
        onValueChange={(value) =>
          onInvoiceTypeChange(value as CreatableInvoiceType)
        }
        size="sm"
        className="min-w-36"
      >
        {(
          Object.entries(INVOICE_TYPE_META) as [
            CreatableInvoiceType,
            (typeof INVOICE_TYPE_META)[CreatableInvoiceType],
          ][]
        )
          .filter(([key]) => !isEdit || INVOICE_TYPE_META[key].supportsDraft)
          .map(([key, meta]) => (
            <option key={key} value={key}>
              {meta.label}
            </option>
          ))}
      </OptionSelect>
      <div className="h-4 w-px bg-border" />
      <StudioToolbarToggle
        label="Logo"
        active={showLogo}
        onToggle={onShowLogoChange}
      />
      <StudioToolbarToggle
        label="Falzmarken"
        active={showFoldMarks}
        onToggle={onShowFoldMarksChange}
      />
      <StudioToolbarToggle
        label="Fenster"
        active={showEnvelopeWindow}
        onToggle={onShowEnvelopeWindowChange}
      />
    </div>
  )
}
