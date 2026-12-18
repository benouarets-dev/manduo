"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  formatEUR,
  SegmentedSwitch,
} from "@/components/documents/studio-controls"
import { Button } from "@/components/ui/button"

import type { CreatableInvoiceType } from "./invoice-meta"

/** Fußleiste des Rechnungs-Studios: Summen, Speichermodus und Aktionen. */
export function InvoiceStudioFooter({
  invoiceType,
  totalNet,
  totalTax,
  totalGross,
  deductedAdvancesGross,
  taxLockedToZero,
  showSaveMode,
  saveMode,
  onSaveModeChange,
  formId,
  submitDisabled,
  submitLabel,
}: {
  invoiceType: CreatableInvoiceType
  totalNet: number
  totalTax: number
  totalGross: number
  deductedAdvancesGross: number
  taxLockedToZero: boolean
  showSaveMode: boolean
  saveMode: "draft" | "issue"
  onSaveModeChange: (next: "draft" | "issue") => void
  formId: string
  submitDisabled: boolean
  submitLabel: string
}) {
  return (
    <>
      <div className="flex flex-wrap items-center gap-4 text-xs">
        <div className="flex items-center gap-1.5">
          <span className="text-muted-foreground">Netto:</span>
          <span className="font-mono font-medium tabular-nums">
            {formatEUR(totalNet)}
          </span>
        </div>
        {!taxLockedToZero && (
          <div className="flex items-center gap-1.5">
            <span className="text-muted-foreground">USt.:</span>
            <span className="font-mono font-medium tabular-nums">
              {formatEUR(totalTax)}
            </span>
          </div>
        )}
        <div className="flex items-center gap-1.5">
          <span className="text-muted-foreground">
            {invoiceType === "final" && deductedAdvancesGross > 0
              ? "Restbetrag:"
              : "Gesamt brutto:"}
          </span>
          <span className="font-mono text-sm font-semibold tabular-nums">
            {formatEUR(Math.max(0, totalGross - deductedAdvancesGross))}
          </span>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2.5">
        {showSaveMode && (
          <div className="w-56">
            <SegmentedSwitch
              value={saveMode}
              onChange={onSaveModeChange}
              options={[
                { value: "draft", label: "Entwurf" },
                { value: "issue", label: "Direkt ausstellen" },
              ]}
            />
          </div>
        )}
        <DialogPrimitive.Close
          render={<Button type="button" variant="ghost" size="sm" />}
        >
          Abbrechen
        </DialogPrimitive.Close>
        <Button type="submit" form={formId} size="sm" disabled={submitDisabled}>
          {submitLabel}
        </Button>
      </div>
    </>
  )
}
