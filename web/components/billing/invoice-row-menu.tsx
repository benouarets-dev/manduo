"use client"

import { DateField } from "@/components/field"
import { todayISO } from "@/lib/dates"
import {
  AlertTriangleIcon,
  BanIcon,
  CheckCircle2Icon,
  DownloadIcon,
  EllipsisIcon,
  EyeIcon,
  FileCode2Icon,
  PencilIcon,
  SendIcon,
} from "lucide-react"
import Link from "next/link"
import { useSearchParams } from "next/navigation"
import { useState } from "react"

import { ActionForm, SubmitButton } from "@/components/action-form"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLinkItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { Invoice } from "@/lib/api"
import { formatAmount } from "@/lib/money"

import {
  cancelNativeInvoice,
  recordInvoicePayment,
  sendNativeInvoice,
} from "./actions"
import {
  canRemindInvoice,
  invoicePDF,
  invoiceXML,
  isEditableInvoice,
} from "./invoice-display"

export function InvoiceRowMenu({
  invoice,
  canCreate,
  canEdit,
}: {
  invoice: Invoice
  canCreate: boolean
  canEdit: boolean
}) {
  const [selected, setSelected] = useState<"issue" | "pay" | "cancel" | null>(
    null
  )
  const searchParams = useSearchParams()
  const href = `/invoices/${invoice.id}`
  const pdf = invoicePDF(invoice)
  const xml = invoiceXML(invoice)
  const canIssue = canCreate && canEdit && isEditableInvoice(invoice)
  const editParams = new URLSearchParams(searchParams)
  editParams.set("edit", invoice.id)
  const canRemind = canCreate && canRemindInvoice(invoice)
  const canChangePayment =
    canCreate &&
    invoice.issuer === "manduo" &&
    (invoice.status === "open" || invoice.status === "partially_paid")
  const remaining = invoice.grossCents - invoice.paidCents
  const canPay = canChangePayment && remaining > 0
  const canCancel =
    canChangePayment &&
    invoice.type !== "cancellation" &&
    invoice.type !== "credit_note"
  const label = invoice.number || invoice.title || "Rechnungsentwurf"
  const actions = {
    issue: {
      title: "Rechnung ausstellen",
      description:
        "Beim Ausstellen wird die Rechnungsnummer vergeben und das ZUGFeRD-PDF archiviert.",
      action: sendNativeInvoice.bind(null, invoice.id),
    },
    pay: {
      title: "Als bezahlt markieren",
      description: `Für ${label} werden ${formatAmount(remaining, invoice.currency)} als Zahlungseingang erfasst.`,
      action: recordInvoicePayment.bind(null, invoice.id, remaining),
    },
    cancel: {
      title: "Rechnung stornieren",
      description: `${label} wird storniert und eine Stornorechnung wird erstellt.`,
      action: cancelNativeInvoice.bind(null, invoice.id),
    },
  }
  const confirmation = selected ? actions[selected] : null

  return (
    <div className="flex justify-end">
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={`Aktionen für ${label}`}
            />
          }
        >
          <EllipsisIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-56">
          <DropdownMenuLinkItem render={<Link href={href} />}>
            <EyeIcon aria-hidden /> Details öffnen
          </DropdownMenuLinkItem>
          {canIssue && (
            <DropdownMenuLinkItem
              render={<Link href={`/invoices?${editParams}`} scroll={false} />}
            >
              <PencilIcon aria-hidden /> Entwurf bearbeiten
            </DropdownMenuLinkItem>
          )}
          {pdf && (
            <DropdownMenuLinkItem render={<a href={pdf} download />}>
              <DownloadIcon aria-hidden /> PDF herunterladen
            </DropdownMenuLinkItem>
          )}
          {xml && (
            <DropdownMenuLinkItem render={<a href={xml} download />}>
              <FileCode2Icon aria-hidden /> XML herunterladen
            </DropdownMenuLinkItem>
          )}
          {(canIssue || canRemind || canPay || canCancel) && (
            <DropdownMenuSeparator />
          )}
          {canIssue && (
            <DropdownMenuItem onClick={() => setSelected("issue")}>
              <SendIcon aria-hidden /> Rechnung ausstellen
            </DropdownMenuItem>
          )}
          {canRemind && (
            <DropdownMenuLinkItem render={<Link href={`${href}#reminders`} />}>
              <AlertTriangleIcon aria-hidden /> Mahnungen öffnen
            </DropdownMenuLinkItem>
          )}
          {canPay && (
            <DropdownMenuItem onClick={() => setSelected("pay")}>
              <CheckCircle2Icon aria-hidden /> Als bezahlt markieren
            </DropdownMenuItem>
          )}
          {canCancel && (
            <DropdownMenuItem
              variant="destructive"
              onClick={() => setSelected("cancel")}
            >
              <BanIcon aria-hidden /> Rechnung stornieren
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      <Dialog
        open={selected !== null}
        onOpenChange={(open) => !open && setSelected(null)}
      >
        {confirmation && (
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{confirmation.title}</DialogTitle>
              <DialogDescription>{confirmation.description}</DialogDescription>
            </DialogHeader>
            <ActionForm
              key={selected}
              action={confirmation.action}
              submit={confirmation.title}
              onSuccess={() => setSelected(null)}
              footer={
                <DialogFooter>
                  <DialogClose
                    render={<Button type="button" variant="outline" />}
                  >
                    Abbrechen
                  </DialogClose>
                  <SubmitButton
                    variant={selected === "cancel" ? "destructive" : "default"}
                  >
                    {confirmation.title}
                  </SubmitButton>
                </DialogFooter>
              }
            >
              {/* Zahlungstag zählt für die EÜR (Zuflussprinzip). */}
              {selected === "pay" && (
                <DateField
                  name="paidOn"
                  label="Zahlungseingang am"
                  defaultValue={todayISO()}
                  required
                />
              )}
            </ActionForm>
          </DialogContent>
        )}
      </Dialog>
    </div>
  )
}
