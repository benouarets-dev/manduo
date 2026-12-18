"use client"

import { CheckIcon, ChevronDownIcon, SearchIcon } from "lucide-react"
import * as React from "react"
import { cn } from "cn"

import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { inputVariants } from "@/components/ui/input"
import { popupRow, popupRowHighlight } from "@/components/ui/popup-styles"
import { Switch } from "@/components/ui/switch"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { positionDiscountLabel } from "@/lib/money"

import { formatEUR } from "./studio-format"

export type ComboboxOption = {
  value: string
  label: string
  sublabel?: string
  badge?: string
  keywords?: string
}

/** Einheitliche Input-Klasse für alle Dokument-Studio-Sidebars (exakt h-9, rounded-lg). */
// Gleicher Rahmen, Fokus und Fehlerzustand wie Input; nur kompaktere Schrift.
export const studioInputClass = cn(
  inputVariants({ size: "base" }),
  "w-full rounded-lg text-xs"
)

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
          className="flex items-center justify-between text-xs font-medium text-muted-foreground"
        >
          <span>{label}</span>
          {optional && (
            <span className="text-[10px] font-normal text-muted-foreground">
              optional
            </span>
          )}
        </label>
      ) : (
        <span className="flex items-center justify-between text-xs font-medium text-muted-foreground">
          <span>{label}</span>
          {optional && (
            <span className="text-[10px] font-normal text-muted-foreground">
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
                          <div className="truncate text-xs text-muted-foreground">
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
          <div className="text-xs text-muted-foreground">{description}</div>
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
        <h3 className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">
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
