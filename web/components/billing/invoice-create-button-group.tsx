"use client"

import {
  ChevronDownIcon,
  FileTextIcon,
  PlusIcon,
  RepeatIcon,
} from "lucide-react"
import Link from "next/link"
import * as React from "react"

import {
  INVOICE_TYPE_META,
  InvoiceCreateDialog,
  type CreatableInvoiceType,
} from "./invoice-create-dialog"
import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type {
  Article,
  Branding,
  Invoice,
  Member,
  Quote,
  SignedAgreement,
  TaxSettings,
} from "@/lib/api"

const recurringHref = "/invoices?view=recurring"

const MENU_TYPES: CreatableInvoiceType[] = [
  "invoice",
  "advance",
  "partial",
  "installment",
  "final",
  "credit_note",
]

/**
 * Split-Button-Group für „Rechnung erstellen“ mit allen verfügbaren Rechnungsarten:
 * Standardrechnung, Abschlagsrechnung, Teilrechnung, Ratenrechnung, Schlussrechnung & Gutschrift.
 */
export function InvoiceCreateButtonGroup({
  customers,
  canCreate,
  articles = [],
  quotes = [],
  existingInvoices = [],
  members = [],
  taxSettings,
  branding,
  ourRef,
  nextInvoiceNumber,
  nextCreditNoteNumber,
  signedAgreements = [],
}: {
  customers: PreviewCustomer[]
  canCreate: boolean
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
  const [open, setOpen] = React.useState(false)
  const [selectedType, setSelectedType] =
    React.useState<CreatableInvoiceType>("invoice")
  const [instanceKey, setInstanceKey] = React.useState(0)

  const openWithType = (type: CreatableInvoiceType) => {
    setSelectedType(type)
    setInstanceKey((k) => k + 1)
    setOpen(true)
  }

  if (!canCreate) {
    return (
      <Button
        variant="outline"
        nativeButton={false}
        render={<Link href={recurringHref} />}
      >
        <RepeatIcon aria-hidden /> Wiederkehrende Rechnungen
      </Button>
    )
  }

  return (
    <>
      <ButtonGroup aria-label="Rechnungsaktionen">
        <Button
          type="button"
          className="px-2.5"
          data-shortcut="new"
          onClick={() => openWithType("invoice")}
        >
          <PlusIcon />
          Rechnung erstellen
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                size="icon"
                aria-label="Rechnungsart wählen"
                className="w-8 border-l! border-primary-foreground/20"
              />
            }
          >
            <ChevronDownIcon className="size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            className="w-auto max-w-[calc(100vw_-_1.5rem)] min-w-72"
          >
            <DropdownMenuGroup>
              {MENU_TYPES.slice(0, 5).map((typeKey) => (
                <DropdownMenuItem
                  key={typeKey}
                  onClick={() => openWithType(typeKey)}
                >
                  <FileTextIcon
                    aria-hidden
                    className="size-4 text-muted-foreground"
                  />
                  {INVOICE_TYPE_META[typeKey].label}
                </DropdownMenuItem>
              ))}
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuItem onClick={() => openWithType("credit_note")}>
                <FileTextIcon
                  aria-hidden
                  className="size-4 text-muted-foreground"
                />
                {INVOICE_TYPE_META.credit_note.label}
              </DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuLinkItem
                render={<Link href={`${recurringHref}&new=1`} />}
              >
                <PlusIcon
                  aria-hidden
                  className="size-4 text-muted-foreground"
                />{" "}
                Wiederkehrende Rechnung erstellen
              </DropdownMenuLinkItem>
              <DropdownMenuLinkItem render={<Link href={recurringHref} />}>
                <RepeatIcon
                  aria-hidden
                  className="size-4 text-muted-foreground"
                />{" "}
                Wiederkehrende Rechnungen
              </DropdownMenuLinkItem>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </ButtonGroup>

      <InvoiceCreateDialog
        key={`inv-studio-${selectedType}-${instanceKey}`}
        initialType={selectedType}
        openControlled={open}
        onOpenControlledChange={setOpen}
        hideTrigger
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
      />
    </>
  )
}
