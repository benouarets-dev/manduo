"use client"

import {
  formatEUR,
  StudioField,
  studioInputClass,
  SwitchRow,
} from "@/components/documents/studio-controls"
import { Checkbox } from "@/components/ui/checkbox"
import { DateInput } from "@/components/ui/date-input"
import type { Invoice } from "@/lib/api"

/** Zusatzfelder der Schlussrechnung: anzurechnende Abschläge und Bauabzugsteuer (§ 48 EStG). */
export function InvoiceFinalSettlementFields({
  customerAdvances,
  selectedAdvanceIds,
  onToggleAdvance,
  constructionWork,
  onConstructionWorkChange,
  exemptionCertNumber,
  onExemptionCertNumberChange,
  exemptionValidUntil,
  onExemptionValidUntilChange,
}: {
  customerAdvances: Invoice[]
  selectedAdvanceIds: string[]
  onToggleAdvance: (id: string, checked: boolean) => void
  constructionWork: boolean
  onConstructionWorkChange: (next: boolean) => void
  exemptionCertNumber: string
  onExemptionCertNumberChange: (value: string) => void
  exemptionValidUntil: string
  onExemptionValidUntilChange: (value: string) => void
}) {
  return (
    <div className="flex flex-col gap-3 pt-2">
      <StudioField label="Anzurechnende Abschlagsrechnungen">
        {customerAdvances.length === 0 ? (
          <p className="text-[11px] text-muted-foreground">
            Keine offenen/bezahlten Abschlagsrechnungen für diesen Kunden
            vorhanden.
          </p>
        ) : (
          <div className="max-h-32 space-y-1.5 overflow-y-auto rounded-lg border bg-muted/20 p-2.5 text-xs">
            {customerAdvances.map((adv) => (
              <label
                key={adv.id}
                className="flex cursor-pointer items-center justify-between gap-2"
              >
                <span className="flex items-center gap-2 truncate">
                  <Checkbox
                    checked={selectedAdvanceIds.includes(adv.id)}
                    onCheckedChange={(checked) =>
                      onToggleAdvance(adv.id, checked)
                    }
                  />
                  <span className="truncate font-mono text-[11px]">
                    {adv.number}
                  </span>
                </span>
                <span className="shrink-0 font-mono text-[11px] tabular-nums">
                  {formatEUR(adv.grossCents)}
                </span>
              </label>
            ))}
          </div>
        )}
      </StudioField>

      <SwitchRow
        label="Bauleistung (§ 48 EStG)"
        description="15 % Bauabzugsteuer berücksichtigen"
        checked={constructionWork}
        onCheckedChange={onConstructionWorkChange}
      />

      {constructionWork && (
        <div className="grid grid-cols-2 gap-2.5">
          <input
            type="text"
            value={exemptionCertNumber}
            onChange={(e) => onExemptionCertNumberChange(e.target.value)}
            placeholder="Freistellung § 48b Nr."
            className={studioInputClass}
          />
          <DateInput
            aria-label="Freistellung gültig bis"
            value={exemptionValidUntil}
            onValueChange={onExemptionValidUntilChange}
            className={studioInputClass}
          />
        </div>
      )}
    </div>
  )
}
