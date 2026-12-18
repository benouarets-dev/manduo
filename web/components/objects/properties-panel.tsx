"use client"

import { CheckIcon, XIcon } from "lucide-react"
import Link from "next/link"
import * as React from "react"
import { toast } from "sonner"

import {
  updateValues,
  type ObjectField,
  type ObjectValues,
} from "@/components/objects/actions"
import { fieldType } from "@/components/objects/field-types"
import { findRecords, type RecordChoice } from "@/components/objects/records"
import { Checkbox } from "@/components/ui/checkbox"
import { DateInput } from "@/components/ui/date-input"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { formatCents } from "@/lib/money"
import { cn } from "@/lib/utils"

const number = new Intl.NumberFormat("de-DE", { maximumFractionDigits: 6 })
const date = new Intl.DateTimeFormat("de-DE", { dateStyle: "medium" })

/**
 * Eigenschaften eines Datensatzes wie in Notion: links der Name mit Symbol, rechts der Wert. Ein
 * Klick bearbeitet den Wert; gespeichert wird beim Verlassen, mit Enter oder bei der Auswahl.
 */
export function PropertiesPanel({
  object,
  id,
  fields,
  initial,
  labels,
  compact = false,
}: {
  object: string
  id: string
  fields: ObjectField[]
  initial: ObjectValues
  /** Namen verknüpfter Datensätze, nach Feldschlüssel. */
  labels: Record<string, RecordChoice>
  /** Schmale Spalte, etwa im Detail-Panel eines Tickets oder Projekts. */
  compact?: boolean
}) {
  const [values, setValues] = React.useState(initial)
  const [relations, setRelations] = React.useState(labels)
  const [editing, setEditing] = React.useState<string | null>(null)
  const [, startTransition] = React.useTransition()

  function save(field: ObjectField, value: unknown, choice?: RecordChoice) {
    const before = values[field.key]
    const empty =
      value === "" ||
      value === null ||
      value === undefined ||
      (Array.isArray(value) && value.length === 0)
    setValues((v) => {
      const next = { ...v }
      if (empty) delete next[field.key]
      else next[field.key] = value
      return next
    })
    if (choice) setRelations((r) => ({ ...r, [field.key]: choice }))
    startTransition(async () => {
      const result = await updateValues(object, id, {
        [field.key]: empty ? null : value,
      })
      if (!result.ok) {
        setValues((v) => ({ ...v, [field.key]: before }))
        toast.error(result.error)
        return
      }
      setValues(result.data)
    })
  }

  return (
    <section aria-label="Eigenschaften" className="flex flex-col">
      {fields.map((field) => {
        const type = fieldType(field.type)
        const value = values[field.key]
        const open = editing === field.key
        return (
          <div
            key={field.key}
            className={cn(
              "grid min-h-9 items-start gap-2",
              compact
                ? // Wie die Detail-Zeilen darüber: Bezeichnung links, Wert rechtsbündig.
                  "grid-cols-[auto_minmax(0,1fr)]"
                : "grid-cols-[minmax(0,10rem)_minmax(0,1fr)] sm:grid-cols-[12rem_minmax(0,1fr)]"
            )}
          >
            <div
              className="flex h-9 items-center gap-2 px-1.5 text-sm text-muted-foreground"
              title={field.description}
            >
              <type.icon aria-hidden className="size-4 shrink-0" />
              <span className="truncate">{field.name}</span>
            </div>
            <div className="min-w-0">
              {field.type === "boolean" ? (
                <label
                  className={cn(
                    "flex h-9 items-center px-1.5",
                    compact && "justify-end"
                  )}
                >
                  <Checkbox
                    checked={value === true}
                    aria-label={field.name}
                    onCheckedChange={(v) => save(field, v === true)}
                  />
                </label>
              ) : open ? (
                <Editor
                  field={field}
                  value={value}
                  onSave={(v, choice) => {
                    setEditing(null)
                    save(field, v, choice)
                  }}
                  onCancel={() => setEditing(null)}
                />
              ) : (
                <button
                  type="button"
                  onClick={() => setEditing(field.key)}
                  aria-label={`${field.name} bearbeiten`}
                  className={cn(
                    "flex min-h-9 w-full items-center rounded-md px-1.5 py-1.5 text-sm transition-colors hover:bg-accent focus-visible:ring-3 focus-visible:ring-ring/35 focus-visible:outline-none",
                    compact ? "justify-end text-right" : "text-left"
                  )}
                >
                  <Display
                    field={field}
                    value={value}
                    relation={relations[field.key]}
                  />
                </button>
              )}
            </div>
          </div>
        )
      })}
    </section>
  )
}

function Pill({ children }: { children: React.ReactNode }) {
  return (
    <span className="inline-flex max-w-full items-center truncate rounded-sm bg-muted px-1.5 py-0.5 text-[13px] leading-4">
      {children}
    </span>
  )
}

function Display({
  field,
  value,
  relation,
}: {
  field: ObjectField
  value: unknown
  relation?: RecordChoice
}) {
  if (value === undefined || value === null || value === "") {
    return <span className="text-muted-foreground">Leer</span>
  }
  switch (field.type) {
    case "number":
      return (
        <span className="tabular-nums">{number.format(Number(value))}</span>
      )
    case "currency":
      return <span className="tabular-nums">{formatCents(Number(value))}</span>
    case "date":
      return <span>{date.format(new Date(`${String(value)}T12:00:00`))}</span>
    case "select":
      return <Pill>{String(value)}</Pill>
    case "multi_select":
      return (
        <span className="flex flex-wrap gap-1">
          {(value as string[]).map((v) => (
            <Pill key={v}>{v}</Pill>
          ))}
        </span>
      )
    case "url":
    case "email":
    case "phone": {
      const href =
        field.type === "email"
          ? `mailto:${String(value)}`
          : field.type === "phone"
            ? `tel:${String(value).replace(/\s/g, "")}`
            : String(value)
      return (
        <a
          href={href}
          target={field.type === "url" ? "_blank" : undefined}
          rel="noreferrer"
          onClick={(e) => e.stopPropagation()}
          className="truncate underline decoration-border underline-offset-4 hover:decoration-foreground"
        >
          {String(value)}
        </a>
      )
    }
    case "relation":
      return relation?.href ? (
        <Link
          href={relation.href}
          onClick={(e) => e.stopPropagation()}
          className="truncate underline decoration-border underline-offset-4 hover:decoration-foreground"
        >
          {relation.label}
        </Link>
      ) : (
        <span className="truncate">{relation?.label ?? "Datensatz"}</span>
      )
    case "long_text":
      return <span className="whitespace-pre-wrap">{String(value)}</span>
    default:
      return <span className="truncate">{String(value)}</span>
  }
}

function Editor({
  field,
  value,
  onSave,
  onCancel,
}: {
  field: ObjectField
  value: unknown
  onSave: (value: unknown, choice?: RecordChoice) => void
  onCancel: () => void
}) {
  const keys = (e: React.KeyboardEvent, commit: () => void) => {
    if (e.key === "Escape") {
      e.preventDefault()
      onCancel()
    } else if (
      e.key === "Enter" &&
      (field.type !== "long_text" || e.metaKey || e.ctrlKey)
    ) {
      e.preventDefault()
      commit()
    }
  }

  switch (field.type) {
    case "select":
      return (
        <Choices
          options={field.options ?? []}
          selected={value ? [String(value)] : []}
          onToggle={(o) => onSave(value === o ? null : o)}
          onDone={onCancel}
        />
      )
    case "multi_select": {
      const current = Array.isArray(value) ? (value as string[]) : []
      return (
        <Choices
          options={field.options ?? []}
          selected={current}
          onToggle={(o) =>
            onSave(
              current.includes(o)
                ? current.filter((x) => x !== o)
                : [...current, o]
            )
          }
          onDone={onCancel}
        />
      )
    }
    case "date":
      return (
        // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- Tastenweiche für die enthaltenen Felder
        <div
          className="py-0.5"
          onKeyDown={(e) => e.key === "Escape" && onCancel()}
        >
          <DateInput
            aria-label={field.name}
            defaultValue={typeof value === "string" ? value : ""}
            onValueChange={(v) => onSave(v)}
          />
        </div>
      )
    case "relation":
      return (
        <RelationPicker
          field={field}
          onPick={(choice) => onSave(choice?.id ?? null, choice ?? undefined)}
          onCancel={onCancel}
        />
      )
    case "long_text":
      return (
        <TextEditor
          multiline
          field={field}
          initial={typeof value === "string" ? value : ""}
          onSave={onSave}
          keys={keys}
        />
      )
    case "currency":
      return (
        <TextEditor
          field={field}
          initial={
            typeof value === "number"
              ? (value / 100).toFixed(2).replace(".", ",")
              : ""
          }
          inputMode="decimal"
          parse={(s) => {
            if (!s.trim()) return null
            const n = Number(s.replace(/\./g, "").replace(",", "."))
            return Number.isFinite(n) ? Math.round(n * 100) : undefined
          }}
          onSave={onSave}
          keys={keys}
        />
      )
    case "number":
      return (
        <TextEditor
          field={field}
          initial={
            typeof value === "number" ? String(value).replace(".", ",") : ""
          }
          inputMode="decimal"
          parse={(s) => {
            if (!s.trim()) return null
            const n = Number(s.replace(",", "."))
            return Number.isFinite(n) ? n : undefined
          }}
          onSave={onSave}
          keys={keys}
        />
      )
    default:
      return (
        <TextEditor
          field={field}
          initial={typeof value === "string" ? value : ""}
          type={
            field.type === "email"
              ? "email"
              : field.type === "url"
                ? "url"
                : field.type === "phone"
                  ? "tel"
                  : "text"
          }
          onSave={onSave}
          keys={keys}
        />
      )
  }
}

function TextEditor({
  field,
  initial,
  multiline,
  type = "text",
  inputMode,
  parse = (s) => s.trim(),
  onSave,
  keys,
}: {
  field: ObjectField
  initial: string
  multiline?: boolean
  type?: string
  inputMode?: React.HTMLAttributes<HTMLInputElement>["inputMode"]
  parse?: (s: string) => unknown
  onSave: (value: unknown) => void
  keys: (e: React.KeyboardEvent, commit: () => void) => void
}) {
  const [text, setText] = React.useState(initial)
  const commit = () => {
    const parsed = parse(text)
    if (parsed === undefined) {
      toast.error(`${field.name}: Bitte eine Zahl eingeben.`)
      return
    }
    onSave(parsed)
  }
  return multiline ? (
    <Textarea
      autoFocus
      aria-label={field.name}
      value={text}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => keys(e, commit)}
    />
  ) : (
    <Input
      autoFocus
      aria-label={field.name}
      type={type}
      inputMode={inputMode}
      value={text}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => keys(e, commit)}
      className="h-9"
    />
  )
}

function Choices({
  options,
  selected,
  onToggle,
  onDone,
}: {
  options: string[]
  selected: string[]
  onToggle: (option: string) => void
  onDone: () => void
}) {
  return (
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- Tastenweiche für die enthaltenen Felder
    <div
      className="flex flex-wrap items-center gap-1 rounded-md border bg-popover p-1.5 shadow-lg"
      onKeyDown={(e) => e.key === "Escape" && onDone()}
    >
      {options.map((o) => {
        const on = selected.includes(o)
        return (
          <button
            key={o}
            type="button"
            aria-pressed={on}
            onClick={() => onToggle(o)}
            className={cn(
              "inline-flex items-center gap-1 rounded-sm px-1.5 py-0.5 text-[13px] transition-colors",
              on ? "bg-foreground text-background" : "bg-muted hover:bg-accent"
            )}
          >
            {on && <CheckIcon aria-hidden className="size-3" />}
            {o}
          </button>
        )
      })}
      <button
        type="button"
        onClick={onDone}
        autoFocus
        className="ml-auto inline-flex size-6 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground"
        aria-label="Fertig"
      >
        <XIcon aria-hidden className="size-3.5" />
      </button>
    </div>
  )
}

function RelationPicker({
  field,
  onPick,
  onCancel,
}: {
  field: ObjectField
  onPick: (choice: RecordChoice | null) => void
  onCancel: () => void
}) {
  const [query, setQuery] = React.useState("")
  const [items, setItems] = React.useState<RecordChoice[]>([])
  const [loading, setLoading] = React.useState(false)
  const latest = React.useRef("")

  React.useEffect(() => {
    const q = query
    latest.current = q
    const timer = window.setTimeout(async () => {
      setLoading(true)
      const found = await findRecords(field.target ?? "", q)
      if (latest.current === q) {
        setItems(found)
        setLoading(false)
      }
    }, 180)
    return () => window.clearTimeout(timer)
  }, [query, field.target])

  return (
    <div className="flex flex-col gap-1 rounded-md border bg-popover p-1.5 shadow-lg">
      <Input
        autoFocus
        aria-label={`${field.name} suchen`}
        placeholder="Suchen …"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") onCancel()
          if (e.key === "Enter" && items[0]) {
            e.preventDefault()
            onPick(items[0])
          }
        }}
        className="h-8"
      />
      <ul className="max-h-56 overflow-y-auto">
        {items.map((item) => (
          <li key={item.id}>
            <button
              type="button"
              onClick={() => onPick(item)}
              className="w-full truncate rounded-sm px-2 py-1.5 text-left text-sm hover:bg-accent"
            >
              {item.label}
            </button>
          </li>
        ))}
        {!loading && items.length === 0 && (
          <li className="px-2 py-1.5 text-sm text-muted-foreground">
            Nichts gefunden.
          </li>
        )}
      </ul>
      <div className="flex justify-between border-t pt-1">
        <button
          type="button"
          onClick={() => onPick(null)}
          className="rounded-sm px-2 py-1 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          Verknüpfung entfernen
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="rounded-sm px-2 py-1 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          Abbrechen
        </button>
      </div>
    </div>
  )
}
