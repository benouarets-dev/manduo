"use client"

import { LockIcon } from "lucide-react"
import Link from "next/link"
import * as React from "react"

import { issueInstallment } from "./actions"
import {
  DocumentLivePreview,
  type PreviewCustomer,
  type PreviewTaxRegime,
} from "@/components/billing/document-live-preview"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField, DateField } from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import type { Billing, TaxSettings } from "@/lib/api"
import { centsToInput, formatCents } from "@/lib/money"
import { smallBusinessTaxNote } from "@/lib/tax-display"

function todayISO() {
  const d = new Date()
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, "0")
  const day = String(d.getDate()).padStart(2, "0")
  return `${y}-${m}-${day}`
}

export function InstallmentIssueDialog({
  draft,
  customer,
  taxSettings,
}: {
  draft: Billing["installmentDrafts"][number]
  customer: PreviewCustomer
  taxSettings?: TaxSettings | null
}) {
  const type = draft.kind === "advance" ? "Abschlagsrechnung" : "Teilrechnung"
  const isSmallBusiness = taxSettings?.taxRegime === "small_business"
  const defaultTaxRate = isSmallBusiness
    ? 0
    : taxSettings?.defaultVatRate && taxSettings.defaultVatRate > 0
      ? taxSettings.defaultVatRate
      : 1900

  const [date, setDate] = React.useState(() => todayISO())
  const [dueDate, setDueDate] = React.useState("")
  const [advanceReceivedOn, setAdvanceReceivedOn] = React.useState("")
  const [taxRate, setTaxRate] = React.useState<number>(defaultTaxRate)
  const [b2bRegime, setB2bRegime] = React.useState<
    "standard" | "reverse_charge" | "eu_b2b"
  >("standard")

  const effectiveRegime: PreviewTaxRegime = isSmallBusiness
    ? "small_business"
    : b2bRegime

  const preview = (
    <DocumentLivePreview
      kind={draft.kind}
      taxSettings={taxSettings}
      customer={customer}
      title={draft.title}
      date={date}
      dueDate={dueDate}
      serviceDate={draft.serviceDate ?? undefined}
      advanceReceivedOn={advanceReceivedOn}
      taxRegime={effectiveRegime}
      items={[
        {
          description: draft.title,
          subtext: draft.description,
          quantity: "1",
          unit: "Psch",
          price: centsToInput(draft.netCents),
          taxRate: effectiveRegime === "standard" ? taxRate : 0,
        },
      ]}
    />
  )

  return (
    <CreateDialog
      compact
      trigger="Rechnung ausstellen"
      title={`${type} ausstellen`}
      description={`${customer.name} · ${formatCents(draft.netCents)}${isSmallBusiness ? "" : " netto"}. Beim Ausstellen wird eine Rechnungsnummer vergeben.`}
      action={issueInstallment.bind(null, draft.id)}
      submit="Rechnung ausstellen"
      preview={preview}
    >
      <IdempotencyKey />
      <input type="hidden" name="taxRegime" value={effectiveRegime} />
      <div className="grid gap-4 sm:grid-cols-2">
        <DateField
          name="date"
          label="Rechnungsdatum"
          value={date}
          onValueChange={setDate}
        />
        <DateField
          name="dueDate"
          label="Fällig am"
          value={dueDate}
          onValueChange={setDueDate}
        />
      </div>
      {draft.kind === "advance" && (
        <DateField
          name="advanceReceivedOn"
          label="Zahlungseingang (falls bereits erfolgt)"
          value={advanceReceivedOn}
          onValueChange={setAdvanceReceivedOn}
        />
      )}
      <div className="flex flex-col gap-2.5 rounded-lg border bg-muted/40 p-3.5 text-xs">
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-start gap-2">
            <LockIcon className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
            <div>
              <p className="font-medium text-foreground">
                Zentrale Steuereinstellung:{" "}
                {isSmallBusiness ? smallBusinessTaxNote : "Regelbesteuerung"}
              </p>
              <p className="text-muted-foreground">
                Wird zentral über das Rechnungsprofil gesteuert.
              </p>
            </div>
          </div>
          <Link
            href="/settings?tab=invoice-profile"
            className="shrink-0 font-medium text-kumo-link hover:underline"
          >
            Rechnungsprofil
          </Link>
        </div>

        {!isSmallBusiness && (
          <div className="grid gap-3 border-t pt-2.5 sm:grid-cols-2">
            <SelectField
              name="_b2bRegime"
              label="Steuerfall"
              value={b2bRegime}
              onValueChange={(value) =>
                setB2bRegime(value as "standard" | "reverse_charge" | "eu_b2b")
              }
            >
              <option value="standard">Regelbesteuerung (Standard)</option>
              <option value="reverse_charge">
                Reverse Charge (§ 13b UStG)
              </option>
              <option value="eu_b2b">EU-B2B (mit USt-IdNr.)</option>
            </SelectField>
            {b2bRegime === "standard" && (
              <SelectField
                name="taxRate"
                label="Umsatzsteuer"
                value={String(taxRate)}
                onValueChange={(value) => setTaxRate(Number(value))}
              >
                <option value="1900">19 %</option>
                <option value="700">7 %</option>
                <option value="0">0 %</option>
              </SelectField>
            )}
          </div>
        )}
      </div>
    </CreateDialog>
  )
}
