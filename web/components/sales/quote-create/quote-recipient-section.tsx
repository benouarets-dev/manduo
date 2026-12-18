"use client"

import { LockIcon } from "lucide-react"
import Link from "next/link"

import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import {
  SearchableCombobox,
  SegmentedSwitch,
  StudioField,
  studioInputClass,
  StudioSection,
} from "@/components/documents/studio-controls"
import { DateInput } from "@/components/ui/date-input"
import { Input } from "@/components/ui/input"

/** Sidebar-Abschnitt „Empfänger & Konditionen“: Kunde, Nummer, Titel, Abrechnungsart und Datumsfelder. */
export function QuoteRecipientSection({
  customers,
  showCustomerPicker,
  customerId,
  onCustomerChange,
  fixedNumber,
  numberOverride,
  onNumberOverrideChange,
  suggestedNumber,
  title,
  onTitleChange,
  billing,
  onBillingChange,
  documentDate,
  onDocumentDateChange,
  until,
  onUntilChange,
  isSmallBusiness,
}: {
  customers?: PreviewCustomer[]
  showCustomerPicker: boolean
  customerId: string
  onCustomerChange: (id: string) => void
  /** Bereits vergebene Angebotsnummer (dann schreibgeschützt). */
  fixedNumber?: string | null
  numberOverride: string | null
  onNumberOverrideChange: (value: string | null) => void
  suggestedNumber: string
  title: string
  onTitleChange: (value: string) => void
  billing: "fixed" | "hourly"
  onBillingChange: (next: "fixed" | "hourly") => void
  documentDate: string
  onDocumentDateChange: (next: string) => void
  until: string
  onUntilChange: (next: string) => void
  isSmallBusiness: boolean
}) {
  return (
    <StudioSection title="Empfänger &amp; Konditionen">
      {showCustomerPicker && customers && (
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
      )}

      <StudioField label="Angebotsnummer" htmlFor="quote-studio-number">
        <Input
          id="quote-studio-number"
          value={fixedNumber ?? numberOverride ?? suggestedNumber}
          placeholder={suggestedNumber}
          maxLength={120}
          readOnly={Boolean(fixedNumber)}
          onChange={(event) =>
            onNumberOverrideChange(
              event.target.value === suggestedNumber ? null : event.target.value
            )
          }
        />
      </StudioField>

      <StudioField label="Angebotstitel" htmlFor="quote-studio-title" optional>
        <input
          id="quote-studio-title"
          type="text"
          value={title}
          onChange={(e) => onTitleChange(e.target.value)}
          placeholder="z. B. Website-Relaunch & CMS"
          className={studioInputClass}
        />
      </StudioField>

      <StudioField label="Abrechnungsart">
        <SegmentedSwitch
          value={billing}
          onChange={onBillingChange}
          options={[
            { value: "fixed", label: "Festpreis" },
            { value: "hourly", label: "Stundenabrechnung" },
          ]}
        />
      </StudioField>

      <div className="grid grid-cols-2 gap-2.5">
        <StudioField label="Angebotsdatum" htmlFor="quote-studio-date">
          <DateInput
            id="quote-studio-date"
            value={documentDate}
            onValueChange={onDocumentDateChange}
            className={studioInputClass}
          />
        </StudioField>
        <StudioField label="Gültig bis" htmlFor="quote-studio-until">
          <DateInput
            id="quote-studio-until"
            value={until}
            onValueChange={onUntilChange}
            className={studioInputClass}
          />
        </StudioField>
      </div>

      {isSmallBusiness && (
        <div className="flex items-center justify-between rounded-lg bg-muted/50 px-3 py-2 text-[11px] text-muted-foreground">
          <span className="inline-flex items-center gap-1.5">
            <LockIcon className="size-3" />
            Kleinunternehmer (§ 19 UStG)
          </span>
          <Link href="/settings?tab=taxes" className="underline">
            Steuern
          </Link>
        </div>
      )}
    </StudioSection>
  )
}
