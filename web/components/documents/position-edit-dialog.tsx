"use client"

import { Trash2Icon } from "lucide-react"
import * as React from "react"

import { splitItemTitleAndDescription } from "@/lib/item-description"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { Article } from "@/lib/api"
import { centsToInput, parseDecimal } from "@/lib/money"

import { SegmentedSwitch, StudioField, SwitchRow } from "./studio-fields"
import { buildUnitOptions, formatEUR } from "./studio-format"

type EditablePositionValues = {
  description: string
  quantity: string
  unit: string
  price: string
  taxRate: number
  discountMode?: "eur" | "percent"
  discountValue?: string
  optional?: boolean
}

/**
 * Dialog zum Bearbeiten einer einzelnen Rechnungs- oder Angebotsposition (Menge, Einheit, Preis, Rabatt, Beschreibung).
 * Öffnet sich beim Klick auf eine Position in der Sidebar oder direkt auf dem Dokument.
 */
export function PositionEditDialog({
  open,
  onOpenChange,
  positionNumber,
  article,
  initialValues,
  taxLockedToZero = false,
  allowDiscount = false,
  allowOptional = false,
  onSave,
  onDelete,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  positionNumber: number
  article?: Article
  initialValues: EditablePositionValues | null
  taxLockedToZero?: boolean
  allowDiscount?: boolean
  allowOptional?: boolean
  onSave: (next: EditablePositionValues) => void
  onDelete?: () => void
}) {
  const id = React.useId()
  const initialSplit = splitItemTitleAndDescription(
    initialValues?.description ?? ""
  )
  const [itemTitle, setItemTitle] = React.useState(initialSplit.title)
  const [itemBody, setItemBody] = React.useState(initialSplit.description)
  const [quantity, setQuantity] = React.useState(initialValues?.quantity ?? "1")
  const [unit, setUnit] = React.useState(initialValues?.unit ?? "Stk")
  const [price, setPrice] = React.useState(initialValues?.price ?? "0,00")
  const [taxRate, setTaxRate] = React.useState(
    taxLockedToZero ? 0 : (initialValues?.taxRate ?? 1900)
  )
  const [discountMode, setDiscountMode] = React.useState<"eur" | "percent">(
    initialValues?.discountMode ?? "eur"
  )
  const [discountValue, setDiscountValue] = React.useState(
    initialValues?.discountValue ?? ""
  )
  const [optional, setOptional] = React.useState(
    initialValues?.optional ?? false
  )

  const unitOptions = buildUnitOptions(article, unit)

  const handleUnitChange = (nextUnit: string) => {
    setUnit(nextUnit)
    if (!article) return
    if (nextUnit === (article.unit || "Stk")) {
      setPrice(centsToInput(article.priceCents))
      return
    }
    const variant = article.unitVariants?.find((v) => v.unit === nextUnit)
    if (variant) {
      const nextPrice =
        variant.priceCents ??
        Math.round((article.priceCents * variant.multiplierMilli) / 1000)
      setPrice(centsToInput(nextPrice))
    }
  }

  const qtyMilli = Math.max(0, parseDecimal(quantity || "0", 3) ?? 0)
  const priceCents = Math.max(0, parseDecimal(price || "0", 2) ?? 0)
  const baseLineNet = Math.round((qtyMilli * priceCents) / 1000)
  const discRaw = parseDecimal(discountValue || "0", 2)
  const invalidDiscount =
    allowDiscount &&
    (discRaw === null ||
      discRaw < 0 ||
      discRaw > (discountMode === "percent" ? 10000 : baseLineNet))
  const discCents =
    allowDiscount && !invalidDiscount && discRaw !== null
      ? discountMode === "percent"
        ? Math.round((baseLineNet * discRaw) / 10000)
        : discRaw
      : 0
  const lineNet = Math.max(0, baseLineNet - discCents)

  const handleConfirm = () => {
    const cleanTitle = itemTitle.trim()
    const cleanBody = itemBody.trim()
    const combinedDescription = cleanBody
      ? `${cleanTitle}\n${cleanBody}`
      : cleanTitle
    onSave({
      description: combinedDescription,
      quantity,
      unit,
      price,
      taxRate: taxLockedToZero ? 0 : taxRate,
      ...(allowDiscount ? { discountMode, discountValue } : {}),
      ...(allowOptional ? { optional } : {}),
    })
    onOpenChange(false)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Position {positionNumber} bearbeiten</DialogTitle>
        </DialogHeader>

        <div className="flex flex-col gap-4 py-1">
          <StudioField label="Artikel-Titel" htmlFor={`${id}-title`}>
            <Input
              id={`${id}-title`}
              type="text"
              value={itemTitle}
              onChange={(e) => setItemTitle(e.target.value)}
              placeholder="z. B. Professionelles Visitenkarten-Design"
              className="font-semibold"
            />
          </StudioField>

          <StudioField
            label="Beschreibung"
            optional
            htmlFor={`${id}-description`}
          >
            <Textarea
              id={`${id}-description`}
              rows={3}
              value={itemBody}
              onChange={(e) => setItemBody(e.target.value)}
              placeholder="Zusätzliche Details zur Leistung oder zum Artikel …"
              className="min-h-24 w-full resize-y leading-relaxed"
            />
          </StudioField>

          <div className="grid grid-cols-2 gap-3">
            <StudioField label="Menge" htmlFor={`${id}-quantity`}>
              <Input
                id={`${id}-quantity`}
                type="text"
                inputMode="decimal"
                value={quantity}
                onChange={(e) => setQuantity(e.target.value)}
                placeholder="z. B. 1,00"
                className="text-right tabular-nums"
              />
            </StudioField>
            <StudioField label="Einheit" htmlFor={`${id}-unit`}>
              <Select
                value={unit}
                onValueChange={(value) => value && handleUnitChange(value)}
              >
                <SelectTrigger id={`${id}-unit`} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {unitOptions.map((opt) => (
                    <SelectItem key={opt.value} value={opt.value}>
                      {opt.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </StudioField>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <StudioField
              label="Einzelpreis netto (EUR)"
              htmlFor={`${id}-price`}
            >
              <Input
                id={`${id}-price`}
                type="text"
                inputMode="decimal"
                value={price}
                onChange={(e) => setPrice(e.target.value)}
                placeholder="0,00"
                className="text-right tabular-nums"
              />
            </StudioField>
            <StudioField label="Umsatzsteuer" htmlFor={`${id}-tax`}>
              <Select
                value={taxLockedToZero ? "0" : String(taxRate)}
                disabled={taxLockedToZero}
                onValueChange={(value) =>
                  value !== null && setTaxRate(Number(value))
                }
              >
                <SelectTrigger id={`${id}-tax`} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="1900">19 %</SelectItem>
                  <SelectItem value="700">7 %</SelectItem>
                  <SelectItem value="0">0 %</SelectItem>
                </SelectContent>
              </Select>
            </StudioField>
          </div>

          {allowDiscount && (
            <div className="grid grid-cols-[1fr_140px] items-end gap-3">
              <StudioField
                label="Positionsrabatt"
                optional
                htmlFor={`${id}-discount`}
              >
                <Input
                  id={`${id}-discount`}
                  type="text"
                  aria-invalid={invalidDiscount}
                  aria-describedby={
                    invalidDiscount ? `${id}-discount-error` : undefined
                  }
                  inputMode="decimal"
                  value={discountValue}
                  onChange={(e) => setDiscountValue(e.target.value)}
                  placeholder="0,00"
                  className="text-right tabular-nums"
                />
              </StudioField>
              <SegmentedSwitch
                value={discountMode}
                onChange={setDiscountMode}
                options={[
                  { value: "eur", label: "EUR" },
                  { value: "percent", label: "%" },
                ]}
              />
              {invalidDiscount && (
                <p
                  id={`${id}-discount-error`}
                  className="col-span-full text-xs text-destructive"
                >
                  Gib einen Rabatt zwischen 0 und{" "}
                  {discountMode === "percent"
                    ? "100 %"
                    : formatEUR(baseLineNet)}{" "}
                  ein.
                </p>
              )}
            </div>
          )}

          {allowOptional && (
            <div className="rounded-lg border bg-muted/20 px-3 py-2">
              <SwitchRow
                label="Optionale Position"
                description="Zählt erst mit, wenn der Kunde diese Position auswählt"
                checked={optional}
                onCheckedChange={setOptional}
              />
            </div>
          )}

          <div className="flex items-center justify-between rounded-lg border bg-muted/30 px-3.5 py-2.5 text-xs">
            <span className="text-muted-foreground">Positions-Summe netto</span>
            <span className="font-mono text-sm font-semibold tabular-nums">
              {formatEUR(lineNet)}
            </span>
          </div>
        </div>

        <DialogFooter className="flex-col-reverse gap-2 sm:flex-row sm:justify-between">
          {onDelete ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-destructive hover:bg-destructive/10 hover:text-destructive"
              onClick={() => {
                onDelete()
                onOpenChange(false)
              }}
            >
              <Trash2Icon className="size-3.5" />
              Entfernen
            </Button>
          ) : (
            <span />
          )}
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => onOpenChange(false)}
            >
              Abbrechen
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={handleConfirm}
              disabled={invalidDiscount}
            >
              Übernehmen
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
