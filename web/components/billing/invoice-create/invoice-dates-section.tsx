"use client"

import { LockIcon } from "lucide-react"
import Link from "next/link"
import type * as React from "react"

import {
  formatEUR,
  SearchableCombobox,
  SegmentedSwitch,
  StudioField,
  studioInputClass,
  StudioSection,
} from "@/components/documents/studio-controls"
import { DateInput } from "@/components/ui/date-input"
import type { Invoice } from "@/lib/api"
import { formatDate } from "@/lib/dates"

import { InvoiceFinalSettlementFields } from "./invoice-final-settlement-fields"
import { PAYMENT_TERM_PRESETS, type CreatableInvoiceType } from "./invoice-meta"

export type B2BOverride = "standard" | "reverse_charge" | "eu_b2b"

/** Sidebar-Abschnitt „Datum & Zahlungsbedingungen“ inkl. typabhängiger Zusatzfelder und Steuerfall. */
export function InvoiceDatesSection({
  invoiceType,
  date,
  onDateChange,
  dueDate,
  onDueDateChange,
  serviceDate,
  onServiceDateChange,
  calculatedPaymentDays,
  onApplyPaymentDays,
  paymentDaysInput,
  onPaymentDaysInputChange,
  paymentTerms,
  onPaymentTermsChange,
  advanceReceivedOn,
  onAdvanceReceivedOnChange,
  customerRefInvoices,
  referenceInvoiceId,
  onReferenceInvoiceIdChange,
  finalSettlement,
  canUseB2BSpecial,
  b2bOverride,
  onB2bOverrideChange,
  isSmallBusiness,
}: {
  invoiceType: CreatableInvoiceType
  date: string
  onDateChange: (next: string) => void
  dueDate: string
  onDueDateChange: (next: string) => void
  serviceDate: string
  onServiceDateChange: (next: string) => void
  calculatedPaymentDays: number | null
  onApplyPaymentDays: (days: number) => void
  paymentDaysInput: string
  onPaymentDaysInputChange: (raw: string) => void
  paymentTerms: string
  onPaymentTermsChange: (value: string) => void
  advanceReceivedOn: string
  onAdvanceReceivedOnChange: (next: string) => void
  customerRefInvoices: Invoice[]
  referenceInvoiceId: string
  onReferenceInvoiceIdChange: (id: string) => void
  finalSettlement: React.ComponentProps<typeof InvoiceFinalSettlementFields>
  canUseB2BSpecial: boolean
  b2bOverride: B2BOverride
  onB2bOverrideChange: (next: B2BOverride) => void
  isSmallBusiness: boolean
}) {
  return (
    <StudioSection title="Datum &amp; Zahlungsbedingungen">
      <div className="grid grid-cols-2 gap-2.5">
        <StudioField
          label={
            invoiceType === "credit_note" ? "Gutschriftdatum" : "Rechnungsdatum"
          }
          htmlFor="inv-studio-date"
        >
          <DateInput
            id="inv-studio-date"
            value={date}
            onValueChange={onDateChange}
            className={studioInputClass}
          />
        </StudioField>
        {invoiceType !== "credit_note" && (
          <StudioField label="Fällig am" htmlFor="inv-studio-due">
            <DateInput
              id="inv-studio-due"
              value={dueDate}
              onValueChange={onDueDateChange}
              className={studioInputClass}
            />
          </StudioField>
        )}
      </div>
      <StudioField
        label="Lieferdatum"
        htmlFor="inv-studio-service-date"
        optional
      >
        <DateInput
          id="inv-studio-service-date"
          value={serviceDate}
          onValueChange={onServiceDateChange}
          className={studioInputClass}
        />
      </StudioField>

      {invoiceType !== "credit_note" && (
        <>
          <StudioField label="Zahlungsziel-Vorlagen">
            <div className="flex flex-wrap gap-1.5">
              {PAYMENT_TERM_PRESETS.map((preset) => {
                const active = calculatedPaymentDays === preset.days
                return (
                  <button
                    key={preset.days}
                    type="button"
                    onClick={() => onApplyPaymentDays(preset.days)}
                    className={`h-7 rounded-md border px-2.5 text-[11px] font-medium transition-colors ${
                      active
                        ? "border-primary bg-primary text-primary-foreground shadow-xs"
                        : "bg-background text-muted-foreground hover:bg-muted hover:text-foreground"
                    }`}
                  >
                    {preset.label}
                  </button>
                )
              })}
            </div>
          </StudioField>
          <StudioField
            label="Zahlungsziel (Tage)"
            htmlFor="inv-studio-payment-days"
          >
            <div className="relative">
              <input
                id="inv-studio-payment-days"
                type="number"
                min={0}
                max={3650}
                step={1}
                value={paymentDaysInput}
                onChange={(e) => onPaymentDaysInputChange(e.target.value)}
                placeholder="14"
                className={`${studioInputClass} pr-11 font-mono tabular-nums`}
              />
              <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-[11px] text-muted-foreground">
                Tage
              </span>
            </div>
          </StudioField>
          <StudioField
            label="Zahlungsbedingungen"
            htmlFor="inv-studio-payment-terms"
          >
            <input
              id="inv-studio-payment-terms"
              type="text"
              value={paymentTerms}
              onChange={(e) => onPaymentTermsChange(e.target.value)}
              placeholder="Zahlungsbedingungen: Zahlung innerhalb von 14 Tagen …"
              className={studioInputClass}
            />
          </StudioField>
        </>
      )}

      {invoiceType === "advance" && (
        <StudioField
          label="Vereinnahmt am (§ 14 Abs. 5 UStG)"
          htmlFor="inv-studio-advance-date"
          optional
        >
          <DateInput
            id="inv-studio-advance-date"
            value={advanceReceivedOn}
            onValueChange={onAdvanceReceivedOnChange}
            className={studioInputClass}
          />
        </StudioField>
      )}

      {invoiceType === "credit_note" && customerRefInvoices.length > 0 && (
        <StudioField label="Bezugsrechnung" optional>
          <SearchableCombobox
            ariaLabel="Bezugsrechnung auswählen"
            options={[
              { value: "", label: "Ohne Bezugsrechnung" },
              ...customerRefInvoices.map((inv) => ({
                value: inv.id,
                label: `${inv.number} · ${inv.title}`,
                sublabel: `${formatDate(inv.date)} · ${formatEUR(inv.grossCents)}`,
              })),
            ]}
            value={referenceInvoiceId}
            onChange={onReferenceInvoiceIdChange}
            placeholder="Rechnung auswählen …"
            searchPlaceholder="Rechnungsnummer oder Titel suchen …"
          />
        </StudioField>
      )}

      {invoiceType === "final" && (
        <InvoiceFinalSettlementFields {...finalSettlement} />
      )}

      {canUseB2BSpecial && (
        <StudioField label="Steuerfall (B2B)">
          <SegmentedSwitch
            value={b2bOverride}
            onChange={onB2bOverrideChange}
            options={[
              { value: "standard", label: "Standard" },
              { value: "reverse_charge", label: "§ 13b" },
              { value: "eu_b2b", label: "EU-B2B" },
            ]}
          />
        </StudioField>
      )}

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
