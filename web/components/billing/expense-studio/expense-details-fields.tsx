"use client"

import { DateInput } from "@/components/ui/date-input"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { BankTransaction, CostCenter, PaymentAccount } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

import { PAID_PRIVATELY } from "./expense-helpers"

/** Belegdetails: Nummer, Daten, Lieferant, Kostenstelle, Zahlungskonto, Tags, Notiz und Zahlungsverknüpfung. */
export function ExpenseDetailsFields({
  voucherType,
  reference,
  onReferenceChange,
  expenseDate,
  onExpenseDateChange,
  vendor,
  onVendorChange,
  vendorSuggestions,
  deliveryDate,
  onDeliveryDateChange,
  title,
  onTitleChange,
  dueDate,
  onDueDateChange,
  discountPercent,
  onDiscountPercentChange,
  discountUntil,
  onDiscountUntilChange,
  paidOn,
  onPaidOnChange,
  paidOnEstimated,
  costCenters,
  costCenterId,
  onCostCenterIdChange,
  paymentAccounts,
  paymentAccountId,
  onPaymentAccountIdChange,
  tagsText,
  onTagsTextChange,
  note,
  onNoteChange,
  paidPrivately,
  linkedPayment,
  onPaymentChoiceChange,
  paymentCandidates,
}: {
  voucherType: "expense" | "income"
  reference: string
  onReferenceChange: (value: string) => void
  expenseDate: string
  onExpenseDateChange: (value: string) => void
  vendor: string
  onVendorChange: (value: string) => void
  vendorSuggestions: string[]
  deliveryDate: string
  onDeliveryDateChange: (value: string) => void
  title: string
  onTitleChange: (value: string) => void
  dueDate: string
  onDueDateChange: (value: string) => void
  /** Skonto in Prozent als Eingabetext („2“, „2,5“). */
  discountPercent: string
  onDiscountPercentChange: (value: string) => void
  discountUntil: string
  onDiscountUntilChange: (value: string) => void
  /** Tag der Bezahlung (Abfluss für die EÜR); leer heißt Belegdatum. */
  paidOn: string
  onPaidOnChange: (value: string) => void
  paidOnEstimated: boolean
  costCenters: CostCenter[]
  costCenterId: string
  onCostCenterIdChange: (value: string) => void
  paymentAccounts: PaymentAccount[]
  paymentAccountId: string
  onPaymentAccountIdChange: (value: string) => void
  tagsText: string
  onTagsTextChange: (value: string) => void
  note: string
  onNoteChange: (value: string) => void
  paidPrivately: boolean
  linkedPayment: string
  onPaymentChoiceChange: (value: string) => void
  paymentCandidates: { tx: BankTransaction; exact: boolean }[]
}) {
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="studio-ref">Belegnummer</Label>
          <Input
            id="studio-ref"
            value={reference}
            onChange={(e) => onReferenceChange(e.target.value)}
            placeholder="z. B. RE-2026-4412"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="studio-date">Belegdatum</Label>
          <DateInput
            id="studio-date"
            value={expenseDate}
            onValueChange={onExpenseDateChange}
          />
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="studio-vendor">
            {voucherType === "income" ? "Kunde / Absender" : "Lieferant"}
          </Label>
          <Input
            id="studio-vendor"
            list="manduo-vendor-list"
            value={vendor}
            onChange={(e) => onVendorChange(e.target.value)}
            placeholder="z. B. Hetzner Online GmbH"
          />
          {vendorSuggestions.length > 0 && (
            <datalist id="manduo-vendor-list">
              {vendorSuggestions.map((v) => (
                <option key={v} value={v} />
              ))}
            </datalist>
          )}
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="studio-delivery">Lieferdatum</Label>
          <DateInput
            id="studio-delivery"
            value={deliveryDate}
            onValueChange={onDeliveryDateChange}
          />
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="studio-title">Bezeichnung</Label>
          <Input
            id="studio-title"
            value={title}
            onChange={(e) => onTitleChange(e.target.value)}
            placeholder="z. B. Cloud-Server November"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="studio-due">Fälligkeit</Label>
          <DateInput
            id="studio-due"
            value={dueDate}
            onValueChange={onDueDateChange}
          />
        </div>
      </div>

      {voucherType === "expense" && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="space-y-1.5">
            <Label htmlFor="studio-discount">Skonto in %</Label>
            <Input
              id="studio-discount"
              inputMode="decimal"
              value={discountPercent}
              onChange={(e) => onDiscountPercentChange(e.target.value)}
              placeholder="z. B. 2"
              aria-describedby="studio-discount-hint"
            />
            <p
              id="studio-discount-hint"
              className="text-xs text-muted-foreground"
            >
              Manduo erinnert zwei Tage vor Ablauf.
            </p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="studio-discount-until">Skonto bis</Label>
            <DateInput
              id="studio-discount-until"
              value={discountUntil}
              onValueChange={onDiscountUntilChange}
            />
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="studio-paid-on">
            {voucherType === "income" ? "Eingegangen am" : "Bezahlt am"}
          </Label>
          <DateInput
            id="studio-paid-on"
            value={paidOn}
            onValueChange={onPaidOnChange}
            aria-describedby="studio-paid-on-hint"
          />
          <p id="studio-paid-on-hint" className="text-xs text-muted-foreground">
            {paidOnEstimated
              ? "Geschätzt aus dem Belegdatum – bitte prüfen. "
              : ""}
            Zählt beim Fertigstellen für die EÜR; leer heißt Belegdatum.
          </p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="studio-cost-center">Kostenstelle</Label>
          <Select
            value={costCenterId || "__none__"}
            onValueChange={(v) =>
              onCostCenterIdChange(!v || v === "__none__" ? "" : v)
            }
          >
            <SelectTrigger id="studio-cost-center" className="w-full">
              <SelectValue placeholder="Keine Kostenstelle" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__none__">Keine Kostenstelle</SelectItem>
              {costCenters.map((cc) => (
                <SelectItem key={cc.id} value={cc.id}>
                  {cc.number ? `${cc.number} – ${cc.name}` : cc.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="studio-payment-account">Zahlungskonto</Label>
          <Select
            value={paymentAccountId || "__none__"}
            onValueChange={(v) =>
              onPaymentAccountIdChange(!v || v === "__none__" ? "" : v)
            }
          >
            <SelectTrigger id="studio-payment-account" className="w-full">
              <SelectValue placeholder="Standardkonto" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__none__">Standardkonto</SelectItem>
              {paymentAccounts.map((acc) => (
                <SelectItem key={acc.id} value={acc.id}>
                  {acc.name}
                </SelectItem>
              ))}
              <SelectItem value={PAID_PRIVATELY}>
                Privat bezahlt (Privateinlage)
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="studio-tags">Tags</Label>
          <Input
            id="studio-tags"
            value={tagsText}
            onChange={(e) => onTagsTextChange(e.target.value)}
            placeholder="z. B. Server, Q4, Projekt-A"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="studio-note">Notiz</Label>
          <Input
            id="studio-note"
            value={note}
            onChange={(e) => onNoteChange(e.target.value)}
            placeholder="Optionaler Buchungsvermerk"
          />
        </div>
        {!paidPrivately && (
          <div className="space-y-1.5 sm:col-span-2">
            <Label htmlFor="studio-payment">Zahlung verknüpfen</Label>
            <Select
              value={linkedPayment || "none"}
              onValueChange={(v) =>
                onPaymentChoiceChange(!v || v === "none" ? "" : v)
              }
            >
              <SelectTrigger id="studio-payment" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="none">
                  {paymentCandidates.length === 0
                    ? "Keine offene Zahlung vorhanden"
                    : "Nicht mit einer Zahlung verknüpfen"}
                </SelectItem>
                {paymentCandidates.map(({ tx, exact }) => (
                  <SelectItem key={tx.id} value={tx.id}>
                    {formatDate(tx.bookingDate)} · {tx.counterparty} ·{" "}
                    {formatCents(tx.amountCents)}
                    {exact ? " · Betrag passt" : ""}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        )}
      </div>
    </div>
  )
}
