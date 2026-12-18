"use client"

import { InfoHint } from "@/components/info-hint"
import { FieldScope } from "@/components/ui/field-scope"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import { TabsContent } from "@/components/ui/tabs"

/** Tab 3: Zahlungsinformationen – Bankverbindung, Steuerangaben und Leitweg-ID. */
export function CustomerPaymentTab({
  isPerson,
  managed,
  iban,
  onIbanChange,
  bic,
  onBicChange,
  vatId,
  onVatIdChange,
  taxNumber,
  onTaxNumberChange,
  leitwegId,
  onLeitwegIdChange,
  showVatId,
  onShowVatIdChange,
}: {
  isPerson: boolean
  managed: boolean | undefined
  iban: string
  onIbanChange: (value: string) => void
  bic: string
  onBicChange: (value: string) => void
  vatId: string
  onVatIdChange: (value: string) => void
  taxNumber: string
  onTaxNumberChange: (value: string) => void
  leitwegId: string
  onLeitwegIdChange: (value: string) => void
  showVatId: boolean
  onShowVatIdChange: (value: boolean) => void
}) {
  return (
    <TabsContent value="zahlung" className="space-y-4">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <FieldScope className="space-y-1.5">
          <Label>IBAN</Label>
          <Input
            value={iban}
            onChange={(e) => onIbanChange(e.target.value)}
            placeholder="DE89 3704 0044 0532 0130 00"
          />
        </FieldScope>
        <FieldScope className="space-y-1.5">
          <Label>BIC</Label>
          <Input
            value={bic}
            onChange={(e) => onBicChange(e.target.value)}
            placeholder="COBADEFFXXX"
          />
        </FieldScope>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        {!isPerson && (
          <FieldScope className="space-y-1.5">
            <Label>Umsatzsteuer-ID</Label>
            <Input
              disabled={managed}
              value={vatId}
              onChange={(e) => onVatIdChange(e.target.value)}
              placeholder="DE123456789"
            />
          </FieldScope>
        )}
        <FieldScope className="space-y-1.5">
          <Label>Steuernummer</Label>
          <Input
            value={taxNumber}
            onChange={(e) => onTaxNumberChange(e.target.value)}
            placeholder="220/204/10381"
          />
        </FieldScope>
      </div>

      {!isPerson && (
        <FieldScope className="space-y-1.5">
          <Label>Leitweg-ID (optional, öffentliche Auftraggeber)</Label>
          <Input
            disabled={managed}
            value={leitwegId}
            onChange={(e) => onLeitwegIdChange(e.target.value)}
            placeholder="04011000-1234512345-06"
          />
        </FieldScope>
      )}

      <div className="flex items-center gap-2.5 pt-1">
        <Switch
          id="show-vat-id"
          checked={showVatId}
          onCheckedChange={onShowVatIdChange}
        />
        <Label htmlFor="show-vat-id" className="cursor-pointer">
          Umsatzsteuer-ID anzeigen
        </Label>
        <InfoHint
          title="USt-IdNr. auf Dokumenten"
          content="Zeigt die hinterlegte USt-IdNr. des Kunden automatisch auf Angeboten, Aufträgen und Rechnungen an."
        />
      </div>
    </TabsContent>
  )
}

/** Tab 4: Konditionen – Skonto, Zahlungsziel und Kundenrabatt. */
export function CustomerConditionsTab({
  skontoDays,
  onSkontoDaysChange,
  skontoPercent,
  onSkontoPercentChange,
  paymentTermDays,
  onPaymentTermDaysChange,
  discountValue,
  onDiscountValueChange,
  discountUnit,
  onDiscountUnitChange,
}: {
  skontoDays: string
  onSkontoDaysChange: (value: string) => void
  skontoPercent: string
  onSkontoPercentChange: (value: string) => void
  paymentTermDays: string
  onPaymentTermDaysChange: (value: string) => void
  discountValue: string
  onDiscountValueChange: (value: string) => void
  discountUnit: "percent" | "euro"
  onDiscountUnitChange: (value: "percent" | "euro") => void
}) {
  return (
    <TabsContent value="conditions" className="space-y-4">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-4">
        <FieldScope className="space-y-1.5">
          <Label>Skonto Tage</Label>
          <Input
            type="number"
            min={0}
            value={skontoDays}
            onChange={(e) => onSkontoDaysChange(e.target.value)}
            placeholder="z. B. 7"
          />
        </FieldScope>
        <FieldScope className="space-y-1.5">
          <Label>Skonto Prozent</Label>
          <Input
            value={skontoPercent}
            onChange={(e) => onSkontoPercentChange(e.target.value)}
            placeholder="z. B. 2,0"
          />
        </FieldScope>
        <FieldScope className="space-y-1.5">
          <Label>Zahlungsziel Tage</Label>
          <Input
            type="number"
            min={0}
            value={paymentTermDays}
            onChange={(e) => onPaymentTermDaysChange(e.target.value)}
            placeholder="z. B. 14"
          />
        </FieldScope>
        <div className="space-y-1.5">
          <Label>Kundenrabatt</Label>
          <div className="grid grid-cols-[1fr_76px] gap-1.5">
            <Input
              value={discountValue}
              onChange={(e) => onDiscountValueChange(e.target.value)}
              placeholder="0"
            />
            <Select
              value={discountUnit}
              onValueChange={(v) =>
                v && onDiscountUnitChange(v as "percent" | "euro")
              }
            >
              <SelectTrigger
                aria-label="Einheit des Rabatts"
                className="w-full"
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="percent">%</SelectItem>
                <SelectItem value="euro">€</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>
      </div>
    </TabsContent>
  )
}
