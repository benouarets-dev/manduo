"use client"

import { BracesIcon, ListIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox"
import { Input } from "@/components/ui/input"

import { lookupAutomationItems, type LookupItem } from "./actions"

const placeholders: Record<string, string> = {
  customers: "Kunde suchen …",
  projects: "Projekt suchen …",
  tickets: "Ticket suchen …",
  crm_tables: "Tabelle suchen …",
}

const empty: Record<string, string> = {
  customers: "Kein Kunde gefunden.",
  projects: "Kein offenes Projekt gefunden.",
  tickets: "Kein offenes Ticket gefunden.",
  crm_tables: "Keine eigene CRM-Tabelle gefunden.",
}

/** Namen bereits aufgelöster Werte, damit gespeicherte Flows nicht bei jedem Rendern nachladen. */
const names = new Map<string, LookupItem>()

export function isExpression(value: string) {
  return value.includes("{{")
}

/**
 * Auswahl eines Datensatzes für Schritt-Parameter. Gespeichert wird die ID; über „Ausdruck“
 * lässt sich stattdessen ein Platzhalter wie {{ trigger.objectId }} eintragen.
 */
export function LookupField({
  id,
  kind,
  value,
  fallback,
  disabled,
  invalid,
  onChange,
}: {
  id: string
  kind: string
  value: string
  /** Standardwert des Parameters, etwa {{ trigger.objectId }}; greift, solange nichts gewählt ist. */
  fallback?: string
  disabled?: boolean
  invalid?: boolean
  onChange: (value: string | undefined) => void
}) {
  const [expression, setExpression] = useState(
    isExpression(value || fallback || "")
  )
  const suggestion =
    fallback && isExpression(fallback) ? fallback : "{{ trigger.objectId }}"
  const [items, setItems] = useState<LookupItem[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [resolved, setResolved] = useState<LookupItem | null>(null)
  const request = useRef(0)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)

  const plain = value && !isExpression(value) ? value : ""
  const selected: LookupItem | null = plain
    ? (names.get(`${kind}:${plain}`) ??
      (resolved?.id === plain ? resolved : { id: plain, label: plain }))
    : null

  // Gespeicherte IDs in Namen auflösen.
  useEffect(() => {
    if (!plain || names.has(`${kind}:${plain}`)) return
    let stale = false
    void lookupAutomationItems(kind, "", [plain]).then((result) => {
      if (stale || !result.ok) return
      const item = result.data[0] ?? {
        id: plain,
        label: plain,
        sublabel: "Nicht gefunden oder nicht sichtbar",
      }
      if (result.data[0]) names.set(`${kind}:${plain}`, item)
      setResolved(item)
    })
    return () => {
      stale = true
    }
  }, [kind, plain])

  useEffect(() => () => clearTimeout(timer.current), [])

  function search(query: string) {
    clearTimeout(timer.current)
    const current = ++request.current
    setLoading(true)
    timer.current = setTimeout(async () => {
      const result = await lookupAutomationItems(kind, query)
      if (current !== request.current) return
      setLoading(false)
      if (!result.ok) {
        setError(result.error)
        return
      }
      setError("")
      for (const item of result.data) names.set(`${kind}:${item.id}`, item)
      setItems(result.data)
    }, 250)
  }

  const toggle = (
    <button
      type="button"
      disabled={disabled}
      className="inline-flex items-center gap-1 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline disabled:opacity-50"
      onClick={() => {
        if (expression) {
          setExpression(false)
          onChange(undefined)
        } else {
          setExpression(true)
          onChange(fallback && isExpression(fallback) ? undefined : suggestion)
        }
      }}
    >
      {expression ? (
        <>
          <ListIcon aria-hidden className="size-3" /> Aus Liste wählen
        </>
      ) : (
        <>
          <BracesIcon aria-hidden className="size-3" /> Ausdruck
        </>
      )}
    </button>
  )

  if (expression) {
    return (
      <div className="space-y-1">
        <Input
          id={id}
          value={value}
          placeholder={suggestion}
          className="font-mono text-xs"
          disabled={disabled}
          aria-invalid={invalid}
          onChange={(e) => onChange(e.target.value)}
        />
        {toggle}
      </div>
    )
  }

  const options =
    selected && !items.some((item) => item.id === selected.id)
      ? [selected, ...items]
      : items

  return (
    <div className="space-y-1">
      <Combobox
        items={options}
        value={selected}
        filter={null}
        disabled={disabled}
        itemToStringLabel={(item: LookupItem) => item.label}
        itemToStringValue={(item: LookupItem) => item.id}
        isItemEqualToValue={(a: LookupItem, b: LookupItem) => a.id === b.id}
        onOpenChange={(open) => {
          if (open && items.length === 0) search("")
        }}
        onInputValueChange={(query, details) => {
          if (details.reason === "input-change") search(query)
        }}
        onValueChange={(item: LookupItem | null) => {
          if (item) names.set(`${kind}:${item.id}`, item)
          onChange(item?.id)
        }}
      >
        <ComboboxInput
          id={id}
          className="w-full"
          placeholder={placeholders[kind] ?? "Suchen …"}
          aria-invalid={invalid}
          disabled={disabled}
          showClear={!!selected}
        />
        <ComboboxContent>
          <ComboboxEmpty>
            {loading
              ? "Suche läuft …"
              : error || (empty[kind] ?? "Keine Treffer.")}
          </ComboboxEmpty>
          <ComboboxList>
            {(item: LookupItem) => (
              <ComboboxItem key={item.id} value={item}>
                <span className="flex min-w-0 flex-col">
                  <span className="truncate">{item.label}</span>
                  {item.sublabel && (
                    <span className="truncate text-xs text-muted-foreground">
                      {item.sublabel}
                    </span>
                  )}
                </span>
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {toggle}
    </div>
  )
}
