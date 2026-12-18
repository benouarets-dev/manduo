"use client"

import { formatEUR } from "@/components/documents/studio-controls"
import { Button } from "@/components/ui/button"

/** Fußleiste des Angebots-Studios: Summen und Aktionen. */
export function QuoteStudioFooter({
  totalNet,
  totalGross,
  onCancel,
  formId,
  submitDisabled,
  submitLabel,
}: {
  totalNet: number
  totalGross: number
  onCancel: () => void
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
        <div className="flex items-center gap-1.5">
          <span className="text-muted-foreground">Gesamt brutto:</span>
          <span className="font-mono text-sm font-semibold tabular-nums">
            {formatEUR(totalGross)}
          </span>
        </div>
      </div>
      <div className="flex items-center gap-2">
        <Button type="button" variant="ghost" size="sm" onClick={onCancel}>
          Abbrechen
        </Button>
        <Button type="submit" form={formId} size="sm" disabled={submitDisabled}>
          {submitLabel}
        </Button>
      </div>
    </>
  )
}
