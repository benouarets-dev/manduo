"use client"

import { CheckIcon, PencilIcon } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"

import { cn } from "cn"

import type { AssistantEvent } from "./actions"
import { Card, pill } from "./session-cards"
import { text } from "./session-helpers"

/** Lesbare Felder der geplanten Aktion; IDs stehen nur in den Rohdaten. */
const fieldLabels: Record<string, string> = {
  title: "Titel",
  kind: "Art",
  subject: "Betreff",
  body: "Text",
  description: "Beschreibung",
  name: "Name",
  firstName: "Vorname",
  lastName: "Nachname",
  email: "E-Mail",
  phone: "Telefon",
  street: "Straße",
  postalCode: "PLZ",
  city: "Ort",
  country: "Land",
  dueDate: "Fällig am",
  priority: "Priorität",
}

/** Auswahlfelder; die Werte entsprechen den enum-Werten der Werkzeuge. */
const choices: Record<string, Record<string, string>> = {
  kind: { note: "Notiz", call: "Anruf", email: "E-Mail", meeting: "Termin" },
  priority: { low: "Niedrig", medium: "Mittel", high: "Hoch" },
}

const customerKinds: Record<string, string> = {
  organization: "Firma",
  person: "Person",
}

const longFields = new Set(["body", "description"])

const dateFormat = new Intl.DateTimeFormat("de-DE", { dateStyle: "medium" })

function display(key: string, value: string) {
  if (choices[key]?.[value]) return choices[key][value]
  if (key === "kind" && customerKinds[value]) return customerKinds[value]
  if (key === "dueDate" && /^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return dateFormat.format(new Date(value + "T00:00:00"))
  }
  return value
}

function argumentValues(args: unknown): Record<string, string> {
  if (!args || typeof args !== "object") return {}
  return Object.fromEntries(
    Object.entries(args as Record<string, unknown>).flatMap(([k, v]) =>
      typeof v === "string" || typeof v === "number" ? [[k, String(v)]] : []
    )
  )
}

const fieldClass =
  "w-full rounded-lg border bg-background px-2.5 py-1.5 text-[13px] outline-none focus:border-ring focus:ring-3 focus:ring-ring/50"

export function ApprovalCard({
  event,
  open,
  busy,
  onDecide,
}: {
  event: AssistantEvent
  open: boolean
  busy: boolean
  onDecide: (
    approve: boolean,
    note: string,
    changes: Record<string, string>
  ) => void
}) {
  const [mode, setMode] = useState<"view" | "edit" | "reject">("view")
  const [note, setNote] = useState("")
  const original = useMemo(
    () => argumentValues(event.data.arguments),
    [event.data.arguments]
  )
  const editable = useMemo(
    () =>
      Array.isArray(event.data.editable)
        ? (event.data.editable as unknown[]).filter(
            (k): k is string => typeof k === "string" && k in fieldLabels
          )
        : [],
    [event.data.editable]
  )
  const [values, setValues] = useState<Record<string, string>>(original)
  const changes = Object.fromEntries(
    editable.flatMap((k) =>
      (values[k] ?? "") !== (original[k] ?? "") ? [[k, values[k] ?? ""]] : []
    )
  )
  const changed = Object.keys(changes).length
  // Felder in fester Reihenfolge; beim Bearbeiten auch leere, die sich ändern lassen.
  const shown = Object.keys(fieldLabels).filter(
    (k) =>
      (original[k] ?? "").trim() !== "" ||
      (mode === "edit" && editable.includes(k))
  )
  const firstField = useRef<HTMLElement | null>(null)

  useEffect(() => {
    if (mode === "edit") firstField.current?.focus()
  }, [mode])

  return (
    <Card eyebrow={`Freigabe · ${text(event.data, "label")}`}>
      {shown.length > 0 ? (
        mode === "edit" ? (
          <div className="space-y-2.5">
            {shown.map((key, index) => {
              const id = `${event.id}-${key}`
              const value = values[key] ?? ""
              const ref = (el: HTMLElement | null) => {
                if (index === 0) firstField.current = el
              }
              const set = (v: string) =>
                setValues((prev) => ({ ...prev, [key]: v }))
              const locked = !editable.includes(key)
              return (
                <div key={key} className="space-y-1">
                  <label
                    htmlFor={id}
                    className="flex items-center gap-1.5 text-[12px] text-muted-foreground"
                  >
                    {fieldLabels[key]}
                    {(values[key] ?? "") !== (original[key] ?? "") && (
                      <span className="size-1.5 rounded-full bg-muted-foreground" />
                    )}
                  </label>
                  {locked ? (
                    <p id={id} className="text-[13px]">
                      {display(key, value)}
                    </p>
                  ) : choices[key] ? (
                    <select
                      id={id}
                      ref={ref}
                      value={value}
                      onChange={(e) => set(e.target.value)}
                      className={cn(fieldClass, "h-8 py-0")}
                    >
                      {Object.entries(choices[key]).map(([v, label]) => (
                        <option key={v} value={v}>
                          {label}
                        </option>
                      ))}
                    </select>
                  ) : longFields.has(key) ? (
                    <textarea
                      id={id}
                      ref={ref}
                      value={value}
                      maxLength={8000}
                      onChange={(e) => set(e.target.value)}
                      className={cn(
                        fieldClass,
                        "[field-sizing:content] max-h-60 min-h-20 resize-none"
                      )}
                    />
                  ) : (
                    <input
                      id={id}
                      ref={ref}
                      type={
                        key === "dueDate"
                          ? "date"
                          : key === "email"
                            ? "email"
                            : "text"
                      }
                      value={value}
                      maxLength={key === "dueDate" ? 10 : 500}
                      onChange={(e) => set(e.target.value)}
                      className={cn(fieldClass, "h-8 py-0")}
                    />
                  )}
                </div>
              )
            })}
          </div>
        ) : (
          <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-[13px]">
            {shown.map((key) => (
              <div key={key} className="contents">
                <dt className="text-muted-foreground">{fieldLabels[key]}</dt>
                <dd
                  className={cn(
                    "min-w-0",
                    longFields.has(key) ? "whitespace-pre-wrap" : "truncate",
                    changes[key] !== undefined && "font-medium"
                  )}
                >
                  {display(key, values[key] ?? "")}
                </dd>
              </div>
            ))}
          </dl>
        )
      ) : (
        <p className="text-sm leading-relaxed whitespace-pre-wrap">
          {text(event.data, "summary")}
        </p>
      )}
      {mode !== "edit" && (
        <details className="group text-[12px] text-muted-foreground">
          <summary className="cursor-pointer list-none hover:text-foreground">
            <span className="group-open:hidden">Rohdaten anzeigen</span>
            <span className="hidden group-open:inline">
              Rohdaten ausblenden
            </span>
          </summary>
          <pre className="mt-2 max-h-48 overflow-auto rounded-lg bg-muted/60 p-3 font-mono text-xs break-all whitespace-pre-wrap">
            {JSON.stringify(event.data.arguments ?? {}, null, 2)}
          </pre>
        </details>
      )}
      {open &&
        (mode === "reject" ? (
          <form
            className="space-y-2"
            onSubmit={(e) => {
              e.preventDefault()
              onDecide(false, note, {})
            }}
          >
            <input
              value={note}
              maxLength={1000}
              autoFocus
              aria-label="Grund für die Ablehnung"
              placeholder="Grund (optional), damit ich es besser mache"
              className="h-9 w-full rounded-full border bg-transparent px-3.5 text-[13px] outline-none placeholder:text-muted-foreground focus:border-ring/50"
              onChange={(e) => setNote(e.target.value)}
            />
            <div className="flex gap-2">
              <button
                type="submit"
                disabled={busy}
                className={cn(pill, "bg-foreground text-background")}
              >
                Ablehnen
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setMode("view")}
                className={cn(pill, "hover:bg-muted")}
              >
                Zurück
              </button>
            </div>
          </form>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => onDecide(true, "", changes)}
              className={cn(pill, "bg-foreground text-background")}
            >
              <CheckIcon aria-hidden className="size-3.5" />
              {changed > 0 ? "Geändert freigeben" : "Freigeben"}
            </button>
            {mode === "edit" ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setValues(original)
                  setMode("view")
                }}
                className={cn(pill, "hover:bg-muted")}
              >
                Änderungen verwerfen
              </button>
            ) : (
              <>
                {editable.length > 0 && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => setMode("edit")}
                    className={cn(pill, "hover:bg-muted")}
                  >
                    <PencilIcon aria-hidden className="size-3.5" />
                    Bearbeiten
                  </button>
                )}
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setMode("reject")}
                  className={cn(pill, "hover:bg-muted")}
                >
                  Ablehnen
                </button>
              </>
            )}
            {changed > 0 && mode === "view" && (
              <span className="text-[12px] text-muted-foreground">
                {changed === 1
                  ? "1 Feld geändert"
                  : `${changed} Felder geändert`}
              </span>
            )}
          </div>
        ))}
    </Card>
  )
}
