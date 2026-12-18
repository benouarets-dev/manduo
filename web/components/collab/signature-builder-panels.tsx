"use client"

import { ChevronDownIcon, PlusIcon, XIcon } from "lucide-react"
import type { PDFDocumentProxy } from "pdfjs-dist"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import type { SignatureField } from "@/lib/api"
import { cn } from "@/lib/utils"

import {
  DRAG_TYPE,
  FIELD_TYPES,
  type FieldType,
  hasOptions,
  type ROLE_COLORS,
} from "./signature-builder-model"
import { PdfPage } from "./signature-pdf"

type RoleColor = (typeof ROLE_COLORS)[number]

/** Seitenminiaturen links neben den Seiten, mit Anzahl der Felder je Seite. */
export function PageThumbnails({
  pdf,
  pages,
  fields,
  currentPage,
  ratio,
  onSelectPage,
}: {
  pdf: PDFDocumentProxy | null
  pages: number
  fields: SignatureField[]
  currentPage: number
  ratio: number
  onSelectPage: (page: number) => void
}) {
  return (
    <nav
      aria-label="Seiten"
      className="hidden flex-col gap-3 overflow-y-auto p-3 lg:flex lg:pt-6"
    >
      {pdf
        ? Array.from({ length: pages }, (_, i) => i + 1).map((page) => {
            const count = fields.filter((f) => f.page === page).length
            return (
              <button
                key={page}
                type="button"
                onClick={() => onSelectPage(page)}
                className="group flex flex-col items-center gap-1 text-xs text-muted-foreground"
              >
                <span
                  className={cn(
                    "relative block w-full overflow-hidden rounded-md border bg-white transition-shadow",
                    currentPage === page
                      ? "ring-2 ring-primary"
                      : "group-hover:ring-1 group-hover:ring-foreground/20"
                  )}
                  style={{ aspectRatio: `1 / ${ratio}` }}
                >
                  <PdfPage pdf={pdf} page={page} width={120} />
                  {count > 0 && (
                    <Badge className="absolute top-1 right-1 px-1.5">
                      {count}
                    </Badge>
                  )}
                </span>
                Seite {page}
              </button>
            )
          })
        : Array.from({ length: 2 }, (_, i) => (
            <Skeleton key={i} className="aspect-[210/297] w-full" />
          ))}
    </nav>
  )
}

/** Einstellungen des ausgewählten Felds in der Feldliste (Bezeichnung, Optionen, Pflicht, Partei). */
export function FieldSettings({
  field,
  roles,
  colorOf,
  update,
  setRole,
  setOption,
  addOption,
  removeOption,
}: {
  field: SignatureField
  roles: string[]
  colorOf: (name: string) => RoleColor
  update: (id: string, patch: Partial<SignatureField>) => void
  setRole: (role: string) => void
  setOption: (field: SignatureField, option: number, value: string) => void
  addOption: (field: SignatureField) => void
  removeOption: (field: SignatureField, option: number) => void
}) {
  return (
    <div className="flex flex-col gap-3 border-t p-3">
      <label className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">
        Bezeichnung
        <Input
          value={field.label}
          maxLength={100}
          onChange={(e) => update(field.id, { label: e.target.value })}
        />
      </label>
      {hasOptions(field.type) && (
        <div className="flex flex-col gap-1.5">
          <span className="text-xs font-medium text-muted-foreground">
            Optionen
          </span>
          <ol className="flex flex-col gap-1.5">
            {(field.options ?? []).map((option, i) => (
              <li key={i} className="flex items-center gap-1.5">
                <span className="w-5 shrink-0 text-right text-xs text-muted-foreground tabular-nums">
                  {i + 1}.
                </span>
                <Input
                  aria-label={`Option ${i + 1}`}
                  value={option}
                  maxLength={100}
                  onChange={(e) => setOption(field, i, e.target.value)}
                />
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Option ${i + 1} entfernen`}
                  disabled={(field.options?.length ?? 0) <= 1}
                  onClick={() => removeOption(field, i)}
                >
                  <XIcon />
                </Button>
              </li>
            ))}
          </ol>
          <Button
            variant="ghost"
            size="sm"
            className="self-start"
            disabled={(field.options?.length ?? 0) >= 50}
            onClick={() => addOption(field)}
          >
            <PlusIcon />
            Option hinzufügen
          </Button>
        </div>
      )}
      {field.type === "date" && (
        <label className="flex cursor-pointer items-start gap-2 text-sm">
          <Switch
            size="sm"
            className="mt-0.5"
            checked={Boolean(field.autoDate)}
            onCheckedChange={(checked) =>
              update(field.id, { autoDate: checked })
            }
          />
          <span className="flex flex-col gap-0.5">
            Datum der Unterschrift eintragen
            <span className="text-xs text-muted-foreground">
              Wird beim Signieren automatisch gesetzt, nicht abgefragt.
            </span>
          </span>
        </label>
      )}
      {field.type === "location" && (
        <p className="text-xs text-muted-foreground">
          Wird beim Signieren abgefragt und, wenn der Standort freigegeben ist,
          per GPS vorausgefüllt. Gespeichert wird nur der Ortsname.
        </p>
      )}
      <div className="flex items-center justify-between gap-2">
        {field.autoDate ? (
          <span />
        ) : (
          <label className="flex cursor-pointer items-center gap-2 text-sm">
            <Switch
              size="sm"
              checked={field.required}
              onCheckedChange={(checked) =>
                update(field.id, { required: checked })
              }
            />
            Pflichtfeld
          </label>
        )}
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button variant="ghost" size="xs" />}>
            Partei ändern
            <ChevronDownIcon aria-hidden />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {roles.map((name) => (
              <DropdownMenuItem
                key={name}
                onClick={() => {
                  update(field.id, { role: name })
                  setRole(name)
                }}
              >
                <span
                  className={cn("size-2.5 rounded-full", colorOf(name).dot)}
                />
                {name}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  )
}

/** Palette der Feldtypen: per Klick zum Platzieren wählen oder auf die Seite ziehen. */
export function FieldPalette({
  placing,
  onPlacingChange,
}: {
  placing: FieldType | null
  onPlacingChange: (type: FieldType | null) => void
}) {
  return (
    <div className="grid grid-cols-3 gap-1.5 pt-2">
      {FIELD_TYPES.map((item) => {
        const Icon = item.icon
        const active = placing === item.type
        return (
          <button
            key={item.type}
            type="button"
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData(DRAG_TYPE, item.type)
              e.dataTransfer.effectAllowed = "copy"
            }}
            onClick={() => onPlacingChange(active ? null : item.type)}
            aria-pressed={active}
            className={cn(
              "relative flex flex-col items-center gap-1 rounded-lg border border-dashed px-1 py-2.5 text-xs transition-colors",
              active
                ? "border-primary bg-primary/10 text-primary"
                : "hover:border-foreground/30 hover:bg-muted/40"
            )}
          >
            <Icon aria-hidden className="size-5" />
            {item.label}
          </button>
        )
      })}
    </div>
  )
}
