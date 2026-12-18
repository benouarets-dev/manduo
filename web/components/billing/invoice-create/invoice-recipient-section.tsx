"use client"

import { FileDownIcon } from "lucide-react"

import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import {
  SearchableCombobox,
  StudioField,
  studioInputClass,
  StudioSection,
} from "@/components/documents/studio-controls"
import { Input } from "@/components/ui/input"
import type { Quote, SignedAgreement } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

import type { CreatableInvoiceType } from "./invoice-meta"

/** Sidebar-Abschnitt „Empfänger & Referenz“: Kunde, Ratenvereinbarung, Angebot, Nummer und Titel. */
export function InvoiceRecipientSection({
  customers,
  customerId,
  onCustomerChange,
  invoiceType,
  customerSignedAgreements,
  installmentAgreementId,
  onInstallmentAgreementChange,
  sortedQuotes,
  quoteId,
  onQuoteChange,
  selectedQuote,
  onImportQuoteItems,
  externalReference,
  onExternalReferenceChange,
  numberLabel,
  numberOverride,
  onNumberOverrideChange,
  suggestedNumber,
  title,
  onTitleChange,
}: {
  customers: PreviewCustomer[]
  customerId: string
  onCustomerChange: (id: string) => void
  invoiceType: CreatableInvoiceType
  customerSignedAgreements: SignedAgreement[]
  installmentAgreementId: string
  onInstallmentAgreementChange: (id: string) => void
  sortedQuotes: Quote[]
  quoteId: string
  onQuoteChange: (id: string) => void
  selectedQuote: Quote | null
  onImportQuoteItems: (quote: Quote) => void
  externalReference: string
  onExternalReferenceChange: (value: string) => void
  numberLabel: string
  numberOverride: string | null
  onNumberOverrideChange: (value: string | null) => void
  suggestedNumber: string
  title: string
  onTitleChange: (value: string) => void
}) {
  return (
    <StudioSection title="Empfänger &amp; Referenz">
      <StudioField label="Kunde">
        <SearchableCombobox
          ariaLabel="Kunde auswählen"
          options={customers.map((c) => ({
            value: c.id,
            label: c.name,
            sublabel: [c.primaryContact, c.city].filter(Boolean).join(" · "),
          }))}
          value={customerId}
          onChange={onCustomerChange}
          placeholder="Kunde auswählen …"
          searchPlaceholder="Kunde oder Ansprechpartner suchen …"
        />
      </StudioField>

      {invoiceType === "installment" && (
        <StudioField label="Unterschriebene Ratenvereinbarung" optional>
          <SearchableCombobox
            ariaLabel="Unterschriebene Ratenvereinbarung auswählen"
            options={[
              { value: "", label: "Ohne Vereinbarung" },
              ...customerSignedAgreements.map((ag) => ({
                value: ag.id,
                label: ag.title,
                sublabel: `Unterschrieben am ${formatDate(ag.signedAt.slice(0, 10))}`,
              })),
            ]}
            value={installmentAgreementId}
            onChange={onInstallmentAgreementChange}
            placeholder="Unterschriebene Vereinbarung wählen …"
            searchPlaceholder="Vereinbarung suchen …"
          />
        </StudioField>
      )}

      <StudioField label="Angebot als Referenz" optional>
        <SearchableCombobox
          ariaLabel="Angebot als Referenz auswählen"
          options={[
            { value: "", label: "Kein Angebot verknüpfen" },
            ...sortedQuotes.map((q) => ({
              value: q.id,
              label: q.number ? `${q.number} · ${q.title}` : q.title,
              sublabel: `${q.customer} · ${formatCents(q.totals.grossCents)}`,
              badge: q.customerId === customerId ? "Kunde" : undefined,
            })),
          ]}
          value={quoteId}
          onChange={onQuoteChange}
          placeholder="Angebot auswählen …"
          searchPlaceholder="Angebotsnummer, Titel oder Kunde suchen …"
        />
        {selectedQuote && selectedQuote.items.length > 0 && (
          <button
            type="button"
            onClick={() => onImportQuoteItems(selectedQuote)}
            className="inline-flex w-fit items-center gap-1 text-[11px] font-medium text-primary hover:underline"
          >
            <FileDownIcon className="size-3" />
            Positionen aus Angebot übernehmen
          </button>
        )}
      </StudioField>

      <StudioField
        label="Externe Referenz"
        htmlFor="inv-studio-ext-ref"
        optional
      >
        <input
          id="inv-studio-ext-ref"
          type="text"
          value={externalReference}
          onChange={(e) => onExternalReferenceChange(e.target.value)}
          maxLength={120}
          placeholder="z. B. Bestell-Nr. / PO-2026-042"
          className={studioInputClass}
        />
      </StudioField>

      <StudioField label={numberLabel} htmlFor="inv-studio-number">
        <Input
          id="inv-studio-number"
          value={numberOverride ?? suggestedNumber}
          placeholder={suggestedNumber}
          maxLength={120}
          onChange={(event) =>
            onNumberOverrideChange(
              event.target.value === suggestedNumber ? null : event.target.value
            )
          }
        />
      </StudioField>

      <StudioField label="Titel / Betreff" htmlFor="inv-studio-title" optional>
        <input
          id="inv-studio-title"
          type="text"
          value={title}
          onChange={(e) => onTitleChange(e.target.value)}
          placeholder="z. B. Projektentwicklung November"
          className={studioInputClass}
        />
      </StudioField>
    </StudioSection>
  )
}
