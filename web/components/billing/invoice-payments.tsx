"use client"

import { PencilIcon } from "lucide-react"
import * as React from "react"

import { setInvoicePaymentDate } from "@/components/billing/actions"
import { ActionForm } from "@/components/action-form"
import { DateField } from "@/components/field"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover"
import type { InvoicePayment } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatAmount } from "@/lib/money"

const sources: Record<InvoicePayment["source"], string> = {
  manual: "Manuell erfasst",
  bank: "Bankabgleich",
  online: "Online-Zahlung",
  card: "Kartenzahlung",
  refund: "Erstattung",
  adjustment: "Ausgleich (z. B. sevDesk)",
  backfill: "Aus Altbestand",
}

/**
 * Zahlungseingänge einer Rechnung mit Datum (Zuflussprinzip der EÜR). Geschätzte Daten
 * sind markiert und lassen sich korrigieren.
 */
export function InvoicePayments({
  invoiceId,
  currency,
  payments,
  canEdit,
}: {
  invoiceId: string
  currency: string
  payments: InvoicePayment[]
  canEdit: boolean
}) {
  if (payments.length === 0) return null
  const estimated = payments.filter((p) => p.estimated).length
  return (
    <section id="payments" className="scroll-mt-20 rounded-xl border bg-card">
      <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
        <h2 className="text-sm font-semibold">Zahlungseingänge</h2>
        {estimated > 0 && (
          <p className="text-xs text-muted-foreground">
            {estimated === 1
              ? "Ein Datum ist geschätzt"
              : `${estimated} Daten sind geschätzt`}{" "}
            – bitte für die EÜR prüfen.
          </p>
        )}
      </div>
      <ul className="divide-y border-t">
        {payments.map((payment) => (
          <li
            key={payment.id}
            className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm"
          >
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2 font-medium">
                {formatDate(payment.paidOn)}
                {payment.estimated && (
                  <Badge variant="warning">geschätzt</Badge>
                )}
              </div>
              <div className="text-xs text-muted-foreground">
                {sources[payment.source]}
              </div>
            </div>
            <span className="tabular-nums">
              {formatAmount(payment.amountCents, currency)}
            </span>
            {canEdit && <PaymentDate invoiceId={invoiceId} payment={payment} />}
          </li>
        ))}
      </ul>
    </section>
  )
}

function PaymentDate({
  invoiceId,
  payment,
}: {
  invoiceId: string
  payment: InvoicePayment
}) {
  const [open, setOpen] = React.useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Datum der Zahlung vom ${formatDate(payment.paidOn)} ändern`}
            title="Datum ändern"
          />
        }
      >
        <PencilIcon aria-hidden />
      </PopoverTrigger>
      <PopoverContent align="end" className="w-72">
        <PopoverTitle>Datum des Zahlungseingangs</PopoverTitle>
        <ActionForm
          action={setInvoicePaymentDate.bind(null, invoiceId, payment.id)}
          submit="Speichern"
          success="Datum gespeichert."
          onSuccess={() => setOpen(false)}
        >
          <DateField
            name="paidOn"
            label="Eingegangen am"
            defaultValue={payment.paidOn}
            required
          />
        </ActionForm>
      </PopoverContent>
    </Popover>
  )
}
