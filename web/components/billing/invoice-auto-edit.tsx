"use client"

import * as React from "react"
import { useRouter } from "next/navigation"

import { InvoiceCreateDialog } from "./invoice-create-dialog"
import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import type {
  Article,
  Branding,
  Invoice,
  Member,
  Quote,
  SignedAgreement,
  TaxSettings,
} from "@/lib/api"

/**
 * Öffnet einen über `?edit=<invoiceId>` angeforderten Rechnungsentwurf sofort im Studio-Dialog
 * und bereinigt den Query-Parameter beim Schließen.
 */
export function InvoiceAutoEdit({
  invoice,
  customers,
  articles,
  quotes,
  existingInvoices,
  members,
  taxSettings,
  branding,
  ourRef,
  nextInvoiceNumber,
  nextCreditNoteNumber,
  signedAgreements = [],
}: {
  invoice: Invoice
  customers: PreviewCustomer[]
  articles?: Article[]
  quotes?: Quote[]
  existingInvoices?: Invoice[]
  members?: Member[]
  taxSettings?: TaxSettings | null
  branding?: Branding | null
  ourRef?: string | null
  nextInvoiceNumber?: string | null
  nextCreditNoteNumber?: string | null
  signedAgreements?: SignedAgreement[]
}) {
  const router = useRouter()
  const [open, setOpen] = React.useState(true)

  const handleOpenChange = (next: boolean) => {
    setOpen(next)
    if (!next && typeof window !== "undefined") {
      const url = new URL(window.location.href)
      if (url.searchParams.has("edit")) {
        url.searchParams.delete("edit")
        router.replace(url.pathname + url.search, { scroll: false })
      }
    }
  }

  return (
    <InvoiceCreateDialog
      key={`auto-edit-${invoice.id}-${invoice.grossCents}-${invoice.title}`}
      invoice={invoice}
      customers={customers}
      articles={articles}
      quotes={quotes}
      existingInvoices={existingInvoices}
      members={members}
      taxSettings={taxSettings}
      branding={branding}
      ourRef={ourRef}
      nextInvoiceNumber={nextInvoiceNumber}
      nextCreditNoteNumber={nextCreditNoteNumber}
      signedAgreements={signedAgreements}
      openControlled={open}
      onOpenControlledChange={handleOpenChange}
      hideTrigger
    />
  )
}
