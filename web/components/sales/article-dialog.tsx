"use client"

import { PencilIcon, PlusIcon, Trash2Icon } from "lucide-react"
import * as React from "react"

import { useFormState } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { STANDARD_DOCUMENT_UNITS } from "@/components/documents/studio-controls"
import { IdempotencyKey } from "@/components/idempotency-key"
import {
  createArticle,
  updateArticle,
} from "@/components/sales/article-actions"
import { FieldError } from "@/components/ui/field"
import type { Article, ArticleCategory } from "@/lib/api"
import { centsToInput, milliToInput, parseDecimal } from "@/lib/money"
import { OptionSelect } from "@/components/ui/option-select"

type VariantRow = {
  key: number
  unit: string
  label: string
  multiplier: string
}

function netToGross(netCents: number, taxRate: number): number {
  return Number((BigInt(netCents) * BigInt(10_000 + taxRate) + 5000n) / 10_000n)
}

function grossToNet(grossCents: number, taxRate: number): number {
  if (taxRate <= 0) return grossCents
  return Number(
    (BigInt(grossCents) * 10_000n + BigInt(10_000 + taxRate) / 2n) /
      BigInt(10_000 + taxRate)
  )
}

function calcVariantCents(
  baseCents: number | null,
  multiplierStr: string
): number | null {
  if (baseCents === null) return null
  const mult = parseDecimal(multiplierStr, 3)
  if (mult === null || mult <= 0) return null
  return Number((BigInt(baseCents) * BigInt(mult) + 500n) / 1000n)
}

function formatEurValue(cents: number | null): string {
  if (cents === null) return "0,00"
  return centsToInput(cents)
}

const inputCls =
  "h-9 w-full rounded-lg border bg-background px-3 text-sm text-foreground outline-none transition-shadow focus:ring-2 focus:ring-ring/40"

function EurInput({
  id,
  name,
  value,
  onChange,
  placeholder = "0,00",
  required,
  readOnly,
  ariaLabel,
}: {
  id?: string
  name?: string
  value: string
  onChange?: (val: string) => void
  placeholder?: string
  required?: boolean
  readOnly?: boolean
  ariaLabel?: string
}) {
  return (
    <div className="relative flex items-center">
      <input
        id={id}
        name={name}
        type="text"
        inputMode="decimal"
        value={value}
        readOnly={readOnly}
        required={required}
        aria-label={ariaLabel}
        placeholder={placeholder}
        onChange={(e) => onChange?.(e.target.value)}
        className={`${inputCls} pr-12 text-right tabular-nums`}
      />
      <span
        aria-hidden
        className="pointer-events-none absolute right-3 text-xs font-medium text-muted-foreground select-none"
      >
        EUR
      </span>
    </div>
  )
}

function useArticleSections({
  article,
  categories,
  suggestedNumber,
}: {
  article?: Article
  categories: ArticleCategory[]
  suggestedNumber?: string
}) {
  const initialName = article?.name ?? ""
  const initialNumber = article?.number ?? suggestedNumber ?? ""
  const initialCategory = article?.categoryId ?? ""
  const initialDescription = article?.description ?? ""
  const initialUnit = article?.unit || "Std"
  const initialTax = article?.taxRate ?? 0
  const initialSaleNet = article?.priceCents ?? 0
  const initialPurchaseNet = article?.purchasePriceCents ?? 0
  function initialVariants(): VariantRow[] {
    return (article?.unitVariants ?? []).map((v, index) => ({
      key: index,
      unit: v.unit,
      label: v.label ?? "",
      multiplier: milliToInput(v.multiplierMilli),
    }))
  }

  const [name, setName] = React.useState(initialName)
  const [number, setNumber] = React.useState(initialNumber)
  const [categoryId, setCategoryId] = React.useState(initialCategory)
  const [description, setDescription] = React.useState(initialDescription)
  const [unit, setUnit] = React.useState(initialUnit)
  const [taxRate, setTaxRate] = React.useState<number>(initialTax)
  const [saleNetStr, setSaleNetStr] = React.useState(() =>
    centsToInput(initialSaleNet)
  )
  const [saleGrossStr, setSaleGrossStr] = React.useState(() =>
    centsToInput(netToGross(initialSaleNet, initialTax))
  )
  const [purchaseNetStr, setPurchaseNetStr] = React.useState(() =>
    centsToInput(initialPurchaseNet)
  )
  const [purchaseGrossStr, setPurchaseGrossStr] = React.useState(() =>
    centsToInput(netToGross(initialPurchaseNet, initialTax))
  )
  const [variants, setVariants] = React.useState(initialVariants)
  const nextKey = React.useRef(variants.length)

  function reset() {
    setName(initialName)
    setNumber(initialNumber)
    setCategoryId(initialCategory)
    setDescription(initialDescription)
    setUnit(initialUnit)
    setTaxRate(initialTax)
    setSaleNetStr(centsToInput(initialSaleNet))
    setSaleGrossStr(centsToInput(netToGross(initialSaleNet, initialTax)))
    setPurchaseNetStr(centsToInput(initialPurchaseNet))
    setPurchaseGrossStr(
      centsToInput(netToGross(initialPurchaseNet, initialTax))
    )
    const rows = initialVariants()
    nextKey.current = rows.length
    setVariants(rows)
  }

  const unitChoices: string[] = []
  const seenUnits = new Set<string>()
  const addUnitChoice = (u: string) => {
    const c = u.trim()
    if (!c || seenUnits.has(c.toLowerCase())) return
    seenUnits.add(c.toLowerCase())
    unitChoices.push(c)
  }
  if (article?.unit) addUnitChoice(article.unit)
  for (const v of variants) {
    if (v.unit) addUnitChoice(v.unit)
  }
  for (const u of STANDARD_DOCUMENT_UNITS) addUnitChoice(u)

  const handleSaleNetChange = (val: string) => {
    setSaleNetStr(val)
    const parsed = parseDecimal(val, 2)
    if (parsed !== null && parsed >= 0) {
      setSaleGrossStr(centsToInput(netToGross(parsed, taxRate)))
    }
  }

  const handleSaleGrossChange = (val: string) => {
    setSaleGrossStr(val)
    const parsed = parseDecimal(val, 2)
    if (parsed !== null && parsed >= 0) {
      setSaleNetStr(centsToInput(grossToNet(parsed, taxRate)))
    }
  }

  const handlePurchaseNetChange = (val: string) => {
    setPurchaseNetStr(val)
    const parsed = parseDecimal(val, 2)
    if (parsed !== null && parsed >= 0) {
      setPurchaseGrossStr(centsToInput(netToGross(parsed, taxRate)))
    }
  }

  const handlePurchaseGrossChange = (val: string) => {
    setPurchaseGrossStr(val)
    const parsed = parseDecimal(val, 2)
    if (parsed !== null && parsed >= 0) {
      setPurchaseNetStr(centsToInput(grossToNet(parsed, taxRate)))
    }
  }

  const handleTaxChange = (nextRate: number) => {
    setTaxRate(nextRate)
    const sNet = parseDecimal(saleNetStr, 2)
    if (sNet !== null && sNet >= 0) {
      setSaleGrossStr(centsToInput(netToGross(sNet, nextRate)))
    }
    const pNet = parseDecimal(purchaseNetStr, 2)
    if (pNet !== null && pNet >= 0) {
      setPurchaseGrossStr(centsToInput(netToGross(pNet, nextRate)))
    }
  }

  const updateVariant = (key: number, patch: Partial<VariantRow>) => {
    setVariants((prev) =>
      prev.map((r) => (r.key === key ? { ...r, ...patch } : r))
    )
  }

  const baseSaleNetCents = parseDecimal(saleNetStr, 2)
  const baseSaleGrossCents =
    baseSaleNetCents !== null ? netToGross(baseSaleNetCents, taxRate) : null

  const sections = [
    {
      value: "details",
      label: "Produktdaten",
      content: (
        <>
          {!article && <IdempotencyKey />}
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-name"
              className="text-xs font-semibold text-foreground"
            >
              Produktname{" "}
              <span aria-hidden className="text-primary">
                *
              </span>
            </label>
            <input
              id="art-name"
              name="name"
              type="text"
              required
              maxLength={160}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="z. B. Website-Entwicklung"
              className={inputCls}
            />
            <ArticleFieldError name="name" />
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-number"
              className="text-xs font-semibold text-foreground"
            >
              Art.-Nr.
            </label>
            <input
              id="art-number"
              name="number"
              type="text"
              required
              maxLength={80}
              value={number}
              onChange={(e) => setNumber(e.target.value)}
              placeholder="1001"
              className={`${inputCls} font-mono`}
            />
            <ArticleFieldError name="number" />
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-category"
              className="text-xs font-semibold text-foreground"
            >
              Kategorie
            </label>
            <OptionSelect
              id="art-category"
              name="categoryId"
              value={categoryId}
              onValueChange={(value) => setCategoryId(value)}
              className="w-full"
            >
              <option value="">Ohne Kategorie</option>
              {categories.map((cat) => (
                <option key={cat.id} value={cat.id}>
                  {cat.name}
                </option>
              ))}
            </OptionSelect>
          </div>
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-description"
              className="text-xs font-medium text-muted-foreground"
            >
              Beschreibung für Angebote &amp; Rechnungen
            </label>
            <textarea
              id="art-description"
              name="description"
              rows={4}
              maxLength={1000}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Optionaler Positionstext, der unter dem Produktnamen auf Dokumenten erscheint …"
              className="w-full rounded-lg border bg-background px-3 py-2 text-sm text-foreground transition-shadow outline-none focus:ring-2 focus:ring-ring/40"
            />
          </div>
          <ArticleFieldError name="description" />
        </>
      ),
    },
    {
      value: "prices",
      label: "Preise & Steuern",
      content: (
        <>
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-purchase-net"
              className="text-xs font-semibold text-foreground"
            >
              Einkaufspreis (Netto)
            </label>
            <EurInput
              id="art-purchase-net"
              name="purchasePriceCents"
              value={purchaseNetStr}
              onChange={handlePurchaseNetChange}
            />
            <ArticleFieldError name="purchasePriceCents" />
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-purchase-gross"
              className="text-xs font-semibold text-foreground"
            >
              Einkaufspreis (Brutto)
            </label>
            <EurInput
              id="art-purchase-gross"
              value={purchaseGrossStr}
              onChange={handlePurchaseGrossChange}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-unit"
              className="text-xs font-semibold text-foreground"
            >
              Standardeinheit
            </label>
            <OptionSelect
              id="art-unit"
              name="unit"
              value={unit}
              onValueChange={(value) => setUnit(value)}
              className="w-full"
            >
              {unitChoices.map((u) => (
                <option key={u} value={u}>
                  {u}
                </option>
              ))}
            </OptionSelect>
            <ArticleFieldError name="unit" />
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-tax"
              className="text-xs font-semibold text-foreground"
            >
              Umsatzsteuer in %
            </label>
            <OptionSelect
              id="art-tax"
              name="taxRate"
              value={String(taxRate)}
              onValueChange={(value) => handleTaxChange(Number(value))}
              className="w-full"
            >
              <option value="0">0%</option>
              <option value="700">7%</option>
              <option value="1900">19%</option>
            </OptionSelect>
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-sale-net"
              className="text-xs font-semibold text-foreground"
            >
              Verkaufspreis (Netto)
            </label>
            <EurInput
              id="art-sale-net"
              name="priceCents"
              value={saleNetStr}
              onChange={handleSaleNetChange}
              required
            />
            <ArticleFieldError name="priceCents" />
          </div>

          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="art-sale-gross"
              className="text-xs font-semibold text-foreground"
            >
              Verkaufspreis (Brutto)
            </label>
            <EurInput
              id="art-sale-gross"
              value={saleGrossStr}
              onChange={handleSaleGrossChange}
            />
          </div>
        </>
      ),
    },
    {
      value: "units",
      label: "Weitere Einheiten",
      content: (
        <div className="flex flex-col gap-3">
          {variants.length > 0 && (
            <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,0.65fr)_auto_minmax(0,1fr)_auto] items-center gap-2 text-xs font-medium text-foreground">
              <span>Einheit</span>
              <span />
              <span>Faktor</span>
              <span />
              <span>Preis (Brutto)</span>
              <span />
            </div>
          )}

          {variants.map((row, idx) => {
            const grossCents = calcVariantCents(
              baseSaleGrossCents,
              row.multiplier
            )
            return (
              <div
                key={row.key}
                className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,0.65fr)_auto_minmax(0,1fr)_auto] items-center gap-2"
              >
                <OptionSelect
                  aria-label={`Weitere Einheit ${idx + 1}`}
                  value={row.unit}
                  onValueChange={(value) =>
                    updateVariant(row.key, { unit: value })
                  }
                  className="w-full"
                >
                  {unitChoices.map((u) => (
                    <option key={u} value={u}>
                      {u}
                    </option>
                  ))}
                </OptionSelect>

                <span className="text-center text-sm font-semibold text-foreground">
                  ×
                </span>

                <input
                  type="text"
                  inputMode="decimal"
                  aria-label={`Faktor Einheit ${idx + 1}`}
                  value={row.multiplier}
                  onChange={(e) =>
                    updateVariant(row.key, { multiplier: e.target.value })
                  }
                  placeholder="10"
                  className={`${inputCls} tabular-nums`}
                />

                <span className="text-center text-sm font-medium text-muted-foreground">
                  =
                </span>

                <EurInput
                  ariaLabel={`Preis Brutto Einheit ${idx + 1}`}
                  value={formatEurValue(grossCents)}
                  onChange={(val) => {
                    const targetGross = parseDecimal(val, 2)
                    if (
                      targetGross !== null &&
                      targetGross > 0 &&
                      baseSaleGrossCents &&
                      baseSaleGrossCents > 0
                    ) {
                      const nextMult = Math.max(
                        1,
                        Math.round((targetGross * 1000) / baseSaleGrossCents)
                      )
                      updateVariant(row.key, {
                        multiplier: milliToInput(nextMult),
                      })
                    }
                  }}
                />

                <button
                  type="button"
                  aria-label={`Einheit ${idx + 1} entfernen`}
                  onClick={() =>
                    setVariants((prev) => prev.filter((r) => r.key !== row.key))
                  }
                  className="inline-flex size-8 items-center justify-center rounded-md text-primary transition-colors hover:bg-destructive/10 hover:text-destructive"
                >
                  <Trash2Icon className="size-4" />
                </button>
              </div>
            )
          })}

          <button
            type="button"
            disabled={variants.length >= 20}
            onClick={() => {
              const unused =
                unitChoices.find(
                  (u) =>
                    u.toLowerCase() !== unit.toLowerCase() &&
                    !variants.some(
                      (v) => v.unit.toLowerCase() === u.toLowerCase()
                    )
                ) || "pauschal"
              setVariants((prev) => [
                ...prev,
                {
                  key: nextKey.current++,
                  unit: unused,
                  label: "",
                  multiplier: "1",
                },
              ])
            }}
            className="inline-flex w-fit items-center gap-1 pt-1 text-sm font-medium text-primary hover:underline disabled:opacity-40"
          >
            <PlusIcon className="size-3.5" />
            Einheit hinzufügen
          </button>

          <input
            type="hidden"
            name="unitVariants"
            value={JSON.stringify(
              variants.map(({ unit, label, multiplier }) => ({
                unit,
                label,
                multiplier,
              }))
            )}
          />
          <ArticleFieldError name="unitVariants" />
        </div>
      ),
    },
  ]
  return { sections, reset }
}

function ArticleFieldError({ name }: { name: string }) {
  const error = useFormState().errors?.[name]
  return error && <FieldError>{error}</FieldError>
}

export function ArticleDialog({
  article,
  categories,
  suggestedNumber,
  open: openProp,
  onOpenChange,
  hideTrigger,
}: {
  article?: Article
  categories: ArticleCategory[]
  suggestedNumber?: string
  open?: boolean
  onOpenChange?: (open: boolean) => void
  hideTrigger?: boolean
}) {
  const [uncontrolledOpen, setUncontrolledOpen] = React.useState(false)
  const { sections, reset } = useArticleSections({
    article,
    categories,
    suggestedNumber,
  })

  function setOpen(next: boolean) {
    reset()
    if (onOpenChange) onOpenChange(next)
    else setUncontrolledOpen(next)
  }
  const title = article ? "Produkt bearbeiten" : "Produkt anlegen"

  return (
    <CreateDialog
      trigger={title}
      title={title}
      icon={article ? <PencilIcon /> : undefined}
      open={openProp ?? uncontrolledOpen}
      onOpenChange={setOpen}
      hideTrigger={hideTrigger}
      action={
        article
          ? updateArticle.bind(null, article.id, article.version)
          : createArticle
      }
      submit={article ? "Speichern" : "Anlegen"}
      sections={sections}
      saveAnywhere={!!article}
    />
  )
}
