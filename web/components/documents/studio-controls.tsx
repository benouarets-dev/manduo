"use client"

import {
  CheckIcon,
  ChevronDownIcon,
  PackageIcon,
  PlusIcon,
  SearchIcon,
  Trash2Icon,
} from "lucide-react"
import Link from "next/link"
import * as React from "react"
import { cn } from "cn"

import { splitItemTitleAndDescription } from "@/lib/item-description"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { Input, inputVariants } from "@/components/ui/input"
import { popupRow, popupRowHighlight } from "@/components/ui/popup-styles"
import { Textarea } from "@/components/ui/textarea"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import type { Article, Member } from "@/lib/api"
import {
  centsToInput,
  formatCents,
  formatQuantityWithUnit,
  parseDecimal,
  positionDiscountLabel,
} from "@/lib/money"

export const STANDARD_DOCUMENT_UNITS = [
  "pauschal",
  "Stk",
  "Std",
  "Pauschale",
  "Tag",
  "Monat",
  "Jahr",
  "km",
  "m",
  "m²",
  "kg",
  "L",
] as const

const eurNumberFmt = new Intl.NumberFormat("de-DE", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

/** Formatiert Cent-Beträge im DIN-5008-Referenzstil mit ISO-Währungscode (z. B. „170,00 EUR“). */
export function formatEUR(cents: number): string {
  return `${eurNumberFmt.format(cents / 100)} EUR`
}

/** Formatiert Menge + Einheit im Referenzstil („pauschal“ oder „1,00 Stk“). */
export function formatDocumentQty(quantityMilli: number, unit: string): string {
  const cleanUnit = unit.trim()
  if (
    (cleanUnit.toLowerCase() === "pauschal" ||
      cleanUnit.toLowerCase() === "pauschale") &&
    quantityMilli === 1000
  ) {
    return "pauschal"
  }
  const value = quantityMilli / 1000
  const formatted = new Intl.NumberFormat("de-DE", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 3,
  }).format(value)
  return formatQuantityWithUnit(quantityMilli, cleanUnit, formatted)
}

type UnitChoice = {
  value: string
  label: string
  priceCents?: number
}

/**
 * Baut eine vollständige, immer auswählbare Einheitenliste für Positionen:
 * Artikel-Grundeinheit + konfigurierte Preisvarianten + gängige Standardeinheiten (z. B. Pauschale, Std, Tag).
 */
function buildUnitOptions(
  article?: Article,
  currentUnit?: string
): UnitChoice[] {
  const out: UnitChoice[] = []
  const seen = new Set<string>()
  const push = (value: string, label?: string, priceCents?: number) => {
    const clean = value.trim()
    if (!clean || seen.has(clean.toLowerCase())) return
    seen.add(clean.toLowerCase())
    out.push({ value: clean, label: label || clean, priceCents })
  }

  if (article?.unit) {
    push(article.unit, article.unit, article.priceCents)
  }
  for (const v of article?.unitVariants ?? []) {
    push(v.unit, v.label || v.unit, v.priceCents ?? article?.priceCents)
  }
  if (currentUnit) {
    push(currentUnit, currentUnit)
  }
  for (const u of STANDARD_DOCUMENT_UNITS) {
    push(u, u)
  }
  return out
}

/** Verschiebt ein Element per Drag & Drop sauber an eine neue Position. */
export function reorderList<T>(list: T[], fromIdx: number, toIdx: number): T[] {
  if (
    fromIdx === toIdx ||
    fromIdx < 0 ||
    toIdx < 0 ||
    fromIdx >= list.length ||
    toIdx >= list.length
  ) {
    return list
  }
  const next = [...list]
  const [moved] = next.splice(fromIdx, 1)
  next.splice(toIdx, 0, moved)
  return next
}

type ComboboxOption = {
  value: string
  label: string
  sublabel?: string
  badge?: string
  keywords?: string
}

/** Einheitliche Input-Klasse für alle Dokument-Studio-Sidebars (exakt h-9, rounded-lg). */
export const studioInputClass =
  "h-9 w-full rounded-lg border bg-background px-3 text-xs text-foreground outline-none transition-shadow focus:ring-2 focus:ring-ring/40 placeholder:text-muted-foreground/70"

/** Einheitliches Formularfeld mit Label und optionalem Hinweis für alle Dokument-Sidebars. */
export function StudioField({
  label,
  htmlFor,
  optional,
  children,
}: {
  label: string
  htmlFor?: string
  optional?: boolean
  children: React.ReactNode
}) {
  return (
    <div className="flex flex-col gap-1.5">
      {htmlFor ? (
        <label
          htmlFor={htmlFor}
          className="flex items-center justify-between text-[11px] font-medium text-muted-foreground"
        >
          <span>{label}</span>
          {optional && (
            <span className="text-[10px] font-normal text-muted-foreground/75">
              optional
            </span>
          )}
        </label>
      ) : (
        <span className="flex items-center justify-between text-[11px] font-medium text-muted-foreground">
          <span>{label}</span>
          {optional && (
            <span className="text-[10px] font-normal text-muted-foreground/75">
              optional
            </span>
          )}
        </span>
      )}
      {children}
    </div>
  )
}

/**
 * Durchsuchbare Dropdown-Box (Combobox) für Kunden, Mitarbeiter/Absender, Vorlagen und Inventar-Artikel.
 */
export function SearchableCombobox({
  options,
  value,
  onChange,
  placeholder = "Auswählen …",
  searchPlaceholder = "Suchen …",
  emptyText = "Keine Einträge gefunden.",
  ariaLabel,
  icon,
}: {
  options: ComboboxOption[]
  value: string
  onChange: (value: string) => void
  placeholder?: string
  searchPlaceholder?: string
  emptyText?: string
  ariaLabel?: string
  icon?: React.ReactNode
}) {
  const [open, setOpen] = React.useState(false)
  const [query, setQuery] = React.useState("")

  const selected = options.find((o) => o.value === value)
  const q = query.trim().toLowerCase()
  const filtered = q
    ? options.filter((o) =>
        `${o.label} ${o.sublabel ?? ""} ${o.badge ?? ""} ${o.keywords ?? ""}`
          .toLowerCase()
          .includes(q)
      )
    : options

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) setQuery("")
      }}
    >
      <PopoverTrigger
        render={
          <button
            type="button"
            aria-label={ariaLabel}
            className={cn(
              inputVariants({ size: "base" }),
              "flex w-full items-center justify-between gap-1.5 text-left"
            )}
          />
        }
      >
        <span className="flex min-w-0 items-center gap-2 truncate">
          {icon}
          <span
            className={
              selected
                ? "truncate font-medium"
                : "truncate text-muted-foreground"
            }
          >
            {selected ? selected.label : placeholder}
          </span>
        </span>
        <ChevronDownIcon className="size-4 shrink-0 text-muted-foreground" />
      </PopoverTrigger>
      <PopoverContent
        align="start"
        sideOffset={6}
        className="w-[340px] gap-1 p-1"
      >
        <div className="flex items-center gap-2 rounded-md border bg-background px-2">
          <SearchIcon className="size-3.5 shrink-0 text-muted-foreground" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={searchPlaceholder}
            autoFocus
            className="h-8 w-full bg-transparent text-xs outline-none placeholder:text-muted-foreground"
          />
        </div>
        <div className="max-h-60 overflow-y-auto">
          {filtered.length === 0 ? (
            <p className="px-2 py-4 text-center text-xs text-muted-foreground">
              {emptyText}
            </p>
          ) : (
            <ul>
              {filtered.map((opt) => {
                const isSelected = opt.value === value
                return (
                  <li key={opt.value}>
                    <button
                      type="button"
                      onClick={() => {
                        onChange(opt.value)
                        setOpen(false)
                        setQuery("")
                      }}
                      className={cn(
                        popupRow,
                        popupRowHighlight,
                        "justify-between text-left hover:bg-accent hover:text-accent-foreground"
                      )}
                    >
                      <div className="min-w-0 flex-1">
                        <div className="truncate">{opt.label}</div>
                        {opt.sublabel && (
                          <div className="truncate text-[11px] text-muted-foreground">
                            {opt.sublabel}
                          </div>
                        )}
                      </div>
                      <div className="flex shrink-0 items-center gap-1.5">
                        {opt.badge && (
                          <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                            {opt.badge}
                          </span>
                        )}
                        {isSelected && (
                          <CheckIcon className="size-3.5 text-primary" />
                        )}
                      </div>
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}

/** Segmentierter Switcher für zwei oder mehr Modi (z. B. Entwurf / Ausstellen, Festpreis / Stunden). */
export function SegmentedSwitch<T extends string>({
  value,
  onChange,
  options,
}: {
  value: T
  onChange: (value: T) => void
  options: { value: T; label: string }[]
}) {
  return (
    <div className="grid h-9 auto-cols-fr grid-flow-col items-stretch rounded-lg border bg-muted/50 p-0.5 text-xs">
      {options.map((opt) => {
        const active = opt.value === value
        return (
          <button
            key={opt.value}
            type="button"
            onClick={() => onChange(opt.value)}
            className={`rounded-md px-2.5 font-medium transition-colors ${
              active
                ? "bg-background text-foreground shadow-xs"
                : "text-muted-foreground hover:text-foreground"
            }`}
          >
            {opt.label}
          </button>
        )
      })}
    </div>
  )
}

/** Kompakte Switch-Zeile mit Label & optionaler Beschreibung. */
export function SwitchRow({
  label,
  description,
  checked,
  onCheckedChange,
}: {
  label: string
  description?: string
  checked: boolean
  onCheckedChange: (checked: boolean) => void
}) {
  return (
    <label className="flex cursor-pointer items-center justify-between gap-3 py-1">
      <div className="min-w-0">
        <div className="text-xs leading-tight font-medium">{label}</div>
        {description && (
          <div className="text-[11px] text-muted-foreground">{description}</div>
        )}
      </div>
      <Switch
        size="sm"
        checked={checked}
        onCheckedChange={(v) => onCheckedChange(Boolean(v))}
      />
    </label>
  )
}

/** Strukturierte Tab-Leiste oben in der Dokument-Studio-Sidebar (z. B. Allgemein | Positionen | Absender). */
export function StudioSidebarTabs<T extends string>({
  tabs,
  value,
  onChange,
}: {
  tabs: { id: T; label: string; badge?: number }[]
  value: T
  onChange: (id: T) => void
}) {
  return (
    <Tabs
      value={value}
      onValueChange={(next) => {
        const tab = tabs.find(({ id }) => id === next)
        if (tab) onChange(tab.id)
      }}
      className="shrink-0 border-b px-4 py-2"
    >
      <TabsList aria-label="Bereiche">
        {tabs.map((tab) => (
          <TabsTrigger key={tab.id} value={tab.id}>
            {tab.label}
            {typeof tab.badge === "number" && (
              <span className="rounded-full bg-muted px-1.5 py-0.5 font-mono text-[10px] leading-none text-muted-foreground tabular-nums">
                {tab.badge}
              </span>
            )}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  )
}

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

/** Strukturierter Abschnitt in der linken Dokument-Studio-Spalte. */
export function StudioSection({
  title,
  action,
  children,
}: {
  title: string
  action?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section className="flex flex-col gap-2">
      <div className="flex items-center justify-between px-0.5">
        <h3 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
          {title}
        </h3>
        {action}
      </div>
      <div className="flex flex-col gap-3 rounded-xl border bg-card p-3.5">
        {children}
      </div>
    </section>
  )
}

export function PaperPositionDiscount({
  cents,
  basisPoints,
}: {
  cents: number
  basisPoints?: number
}) {
  return (
    <div className="col-start-2 col-end-6 flex justify-between gap-2 text-[10.5px] text-slate-600 tabular-nums">
      <span>{positionDiscountLabel(basisPoints)}</span>
      <span className="shrink-0">{formatEUR(-cents)}</span>
    </div>
  )
}

/**
 * Inventar-Artikel-Suchbox: Erlaubt ausschließlich das Hinzufügen von aktiven Artikeln aus dem Inventar.
 */
export function InventoryArticlePicker({
  articles,
  onSelect,
  triggerLabel = "Artikel aus Inventar hinzufügen",
  compact = false,
}: {
  articles: Article[]
  onSelect: (article: Article) => void
  triggerLabel?: string
  compact?: boolean
}) {
  const [open, setOpen] = React.useState(false)
  const [query, setQuery] = React.useState("")

  const activeArticles = React.useMemo(
    () => articles.filter((a) => !a.archivedAt),
    [articles]
  )
  const q = query.trim().toLowerCase()
  const filtered = q
    ? activeArticles.filter((a) =>
        `${a.number} ${a.name} ${a.description} ${a.categoryName ?? ""} je ${a.unit || "Stk"}`
          .toLowerCase()
          .includes(q)
      )
    : activeArticles

  if (activeArticles.length === 0) {
    return (
      <div className="rounded-lg border border-dashed bg-muted/20 p-3 text-xs text-muted-foreground">
        <p className="font-medium text-foreground">
          Noch keine Artikel im Inventar
        </p>
        <p className="mt-0.5 text-[11px]">
          Positionen können nur aus dem Inventar gewählt werden. Lege zuerst
          mindestens einen Artikel an.
        </p>
        <Button
          variant="outline"
          size="sm"
          className="mt-2 h-7 text-xs"
          nativeButton={false}
          render={<Link href="/articles" />}
        >
          <PackageIcon className="size-3.5" />
          Zum Inventar
        </Button>
      </div>
    )
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) setQuery("")
      }}
    >
      <PopoverTrigger
        render={
          compact ? (
            <button
              type="button"
              className="inline-flex items-center gap-1 rounded-md border border-sky-200 bg-white/95 px-2 py-0.5 text-[10.5px] font-medium text-sky-700 shadow-xs hover:bg-sky-50"
            />
          ) : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-9 w-full justify-between rounded-lg px-3 text-xs"
            />
          )
        }
      >
        <span className="inline-flex items-center gap-1.5">
          <PlusIcon className="size-3.5" />
          {triggerLabel}
        </span>
        {!compact && <SearchIcon className="size-3.5 opacity-60" />}
      </PopoverTrigger>
      <PopoverContent
        align="start"
        sideOffset={6}
        className="w-[360px] gap-1 p-1"
      >
        <div className="flex items-center gap-2 rounded-md border bg-background px-2">
          <SearchIcon className="size-3.5 shrink-0 text-muted-foreground" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="Artikel suchen"
            placeholder="Nach Artikeln suchen …"
            autoFocus
            className="h-8 w-full bg-transparent text-xs outline-none placeholder:text-muted-foreground"
          />
        </div>
        <div className="max-h-64 overflow-y-auto">
          {filtered.length === 0 ? (
            <p className="px-2 py-4 text-center text-xs text-muted-foreground">
              Kein passender Inventar-Artikel gefunden.
            </p>
          ) : (
            <ul>
              {filtered.map((art) => (
                <li key={art.id}>
                  <button
                    type="button"
                    onClick={() => {
                      onSelect(art)
                      setOpen(false)
                      setQuery("")
                    }}
                    className={cn(
                      popupRow,
                      popupRowHighlight,
                      "justify-between text-left hover:bg-accent hover:text-accent-foreground"
                    )}
                  >
                    <span
                      className="min-w-0 flex-1 truncate font-medium"
                      title={art.name}
                    >
                      {art.name}
                    </span>
                    <span className="shrink-0 text-right font-mono text-[11px] font-medium tabular-nums">
                      {formatCents(art.priceCents)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}

/**
 * Kopfzeilen- & Absender-Auswahl (Mitarbeiter mit externem Zeichen, Absenderzeile, Logo/Falzmarken/Fenster).
 */
export function HeaderSenderControls({
  members,
  selectedSenderName,
  selectedOurRef,
  onSelectSender,
  senderLinePresets,
  senderLine,
  onSenderLineChange,
  showLogo,
  onShowLogoChange,
  showFoldMarks,
  onShowFoldMarksChange,
  showEnvelopeWindow,
  onShowEnvelopeWindowChange,
  hideDisplayToggles = false,
}: {
  members: Member[]
  selectedSenderName: string
  selectedOurRef: string
  onSelectSender: (name: string, externalRef: string) => void
  senderLinePresets: { label: string; value: string }[]
  senderLine: string
  onSenderLineChange: (line: string) => void
  showLogo: boolean
  onShowLogoChange: (v: boolean) => void
  showFoldMarks: boolean
  onShowFoldMarksChange: (v: boolean) => void
  showEnvelopeWindow: boolean
  onShowEnvelopeWindowChange: (v: boolean) => void
  hideDisplayToggles?: boolean
}) {
  const memberOptions: ComboboxOption[] = members.map((m) => ({
    value: m.id,
    label: m.name,
    sublabel: m.email,
    badge: m.externalRef,
  }))
  const matchedMember = members.find(
    (m) =>
      (selectedOurRef && m.externalRef === selectedOurRef) ||
      m.name === selectedSenderName
  )

  return (
    <StudioSection title="Kopfzeile &amp; Absender">
      {members.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="text-[11px] font-medium text-muted-foreground">
            Absender / Bearbeiter
          </span>
          <SearchableCombobox
            ariaLabel="Absender / Bearbeiter wählen"
            options={memberOptions}
            value={matchedMember?.id ?? ""}
            onChange={(id) => {
              const m = members.find((item) => item.id === id)
              if (m) onSelectSender(m.name, m.externalRef)
            }}
            placeholder={selectedSenderName || "Mitarbeiter wählen …"}
            searchPlaceholder="Mitarbeiter oder Zeichen (z. B. BB-1000) suchen …"
          />
        </div>
      )}

      {senderLinePresets.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="text-[11px] font-medium text-muted-foreground">
            Kopfzeile / Absenderzeile
          </span>
          <SearchableCombobox
            ariaLabel="Absenderzeile wählen"
            options={senderLinePresets.map((p) => ({
              value: p.value,
              label: p.label,
              sublabel: p.value,
            }))}
            value={senderLine}
            onChange={onSenderLineChange}
            placeholder="Standard-Absenderzeile"
            searchPlaceholder="Absenderzeile suchen …"
          />
        </div>
      )}

      {!hideDisplayToggles && (
        <div className="flex flex-col divide-y pt-1">
          <SwitchRow
            label="Logo in Kopfzeile"
            checked={showLogo}
            onCheckedChange={onShowLogoChange}
          />
          <SwitchRow
            label="DIN-5008-Falzmarken"
            checked={showFoldMarks}
            onCheckedChange={onShowFoldMarksChange}
          />
          <SwitchRow
            label="Umschlagfenster prüfen"
            description="Zeigt das DIN-lang-Fenster als Hilfe"
            checked={showEnvelopeWindow}
            onCheckedChange={onShowEnvelopeWindowChange}
          />
        </div>
      )}
    </StudioSection>
  )
}

/**
 * Layout-neutrales Inline-Eingabefeld direkt auf dem A4-Papier:
 * Im Ruhezustand komplett unsichtbar (0px Rahmen/Padding), erst bei Hover/Fokus erscheint ein dezenter Ring.
 */
export const paperInputClass =
  "w-full border-0 bg-transparent p-0 m-0 outline-none shadow-none rounded-[2px] transition-shadow hover:ring-1 hover:ring-sky-400/50 focus:ring-1 focus:ring-sky-500/80 focus:bg-sky-50/35 placeholder:text-slate-400/80"

type TablePageSlice<T> = {
  rows: { item: T; globalIndex: number }[]
  showTotals: boolean
}

/**
 * Verteilt Positionen und Summenblock bei langen Rechnungen und Angeboten sauber auf Folgeseiten.
 */
export function paginateDocumentRows<T>(
  rows: T[],
  estimateRowWeight: (row: T) => number,
  page1Capacity = 16,
  nextPageCapacity = 28,
  totalsWeight = 6
): TablePageSlice<T>[] {
  if (rows.length === 0) {
    return [{ rows: [], showTotals: true }]
  }
  const pages: {
    rows: { item: T; globalIndex: number }[]
    used: number
    capacity: number
  }[] = [{ rows: [], used: 0, capacity: page1Capacity }]

  rows.forEach((item, globalIndex) => {
    const w = estimateRowWeight(item)
    const cur = pages[pages.length - 1]
    if (cur.rows.length > 0 && cur.used + w > cur.capacity) {
      pages.push({
        rows: [{ item, globalIndex }],
        used: w,
        capacity: nextPageCapacity,
      })
    } else {
      cur.rows.push({ item, globalIndex })
      cur.used += w
    }
  })

  const slices: TablePageSlice<T>[] = pages.map((p) => ({
    rows: p.rows,
    showTotals: false,
  }))
  const last = pages[pages.length - 1]
  if (last.used + totalsWeight <= last.capacity) {
    slices[slices.length - 1].showTotals = true
  } else {
    slices.push({ rows: [], showTotals: true })
  }
  return slices
}
