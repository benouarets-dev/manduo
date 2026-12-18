"use client"

import {
  AlignLeftIcon,
  ArrowDownIcon,
  ArrowUpIcon,
  CalendarIcon,
  CheckCircle2Icon,
  CheckSquareIcon,
  ChevronDownSquareIcon,
  CircleDotIcon,
  CopyIcon,
  GripVerticalIcon,
  HashIcon,
  MailIcon,
  MonitorIcon,
  PhoneIcon,
  ShieldCheckIcon,
  SmartphoneIcon,
  Trash2Icon,
  TypeIcon,
  type LucideIcon,
} from "lucide-react"
import * as React from "react"

import { ActionForm } from "@/components/action-form"
import { saveWebForm } from "@/components/forms/actions"
import { TextAreaField, TextField } from "@/components/field"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { DateInput } from "@/components/ui/date-input"
import { Input } from "@/components/ui/input"
import type { WebForm, WebFormField } from "@/lib/api"
import { OptionSelect } from "@/components/ui/option-select"

export const DEFAULT_FORM_FIELDS: WebFormField[] = [
  {
    key: "name",
    label: "Name",
    type: "text",
    required: true,
    mapTo: "name",
    placeholder: "Vor- und Nachname",
  },
  {
    key: "email",
    label: "E-Mail-Adresse",
    type: "email",
    required: true,
    mapTo: "email",
    placeholder: "name@unternehmen.de",
  },
  {
    key: "company",
    label: "Unternehmen",
    type: "text",
    required: false,
    mapTo: "company",
    placeholder: "Firma GmbH",
  },
  {
    key: "subject",
    label: "Betreff",
    type: "text",
    required: true,
    mapTo: "subject",
    placeholder: "Worum geht es?",
  },
  {
    key: "message",
    label: "Nachricht",
    type: "textarea",
    required: true,
    mapTo: "message",
    placeholder: "Beschreibe kurz dein Vorhaben …",
  },
  {
    key: "privacy",
    label:
      "Ich stimme der Verarbeitung meiner Angaben gemäß Datenschutzerklärung zu.",
    type: "consent",
    required: true,
  },
]

const PALETTE: {
  type: WebFormField["type"]
  label: string
  defaultLabel: string
  defaultPlaceholder?: string
  defaultOptions?: string[]
  icon: LucideIcon
}[] = [
  {
    type: "text",
    label: "Textfeld",
    defaultLabel: "Textfeld",
    defaultPlaceholder: "Eingabe …",
    icon: TypeIcon,
  },
  {
    type: "email",
    label: "E-Mail",
    defaultLabel: "E-Mail-Adresse",
    defaultPlaceholder: "name@beispiel.de",
    icon: MailIcon,
  },
  {
    type: "tel",
    label: "Telefon",
    defaultLabel: "Telefonnummer",
    defaultPlaceholder: "+49 …",
    icon: PhoneIcon,
  },
  {
    type: "textarea",
    label: "Mehrzeilig",
    defaultLabel: "Nachricht",
    defaultPlaceholder: "Deine Nachricht …",
    icon: AlignLeftIcon,
  },
  {
    type: "select",
    label: "Dropdown",
    defaultLabel: "Leistung wählen",
    defaultOptions: ["Website", "Web-App", "Beratung"],
    icon: ChevronDownSquareIcon,
  },
  {
    type: "radio",
    label: "Radio-Auswahl",
    defaultLabel: "Zeitrahmen",
    defaultOptions: ["Sofort", "In 1–3 Monaten", "Später"],
    icon: CircleDotIcon,
  },
  {
    type: "checkbox",
    label: "Checkbox",
    defaultLabel: "Rückruf gewünscht",
    icon: CheckSquareIcon,
  },
  {
    type: "date",
    label: "Datum",
    defaultLabel: "Wunschtermin",
    icon: CalendarIcon,
  },
  {
    type: "number",
    label: "Zahl",
    defaultLabel: "Budget (€)",
    defaultPlaceholder: "5000",
    icon: HashIcon,
  },
  {
    type: "consent",
    label: "DSGVO-Consent",
    defaultLabel:
      "Ich stimme der Verarbeitung meiner Daten gemäß Datenschutzerklärung zu.",
    icon: ShieldCheckIcon,
  },
]

/** Interaktive 1:1 Live-Vorschau des Formulars (Desktop / Mobil umschaltbar + Test-Absenden). */
export function FormLivePreview({
  title,
  description,
  submitLabel,
  successMessage,
  fields,
  selectedIndex,
  onSelectField,
}: {
  title: string
  description: string
  submitLabel: string
  successMessage: string
  fields: WebFormField[]
  selectedIndex?: number
  onSelectField?: (idx: number) => void
}) {
  const [viewport, setViewport] = React.useState<"desktop" | "mobile">(
    "desktop"
  )
  const [simulatedSuccess, setSimulatedSuccess] = React.useState(false)

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
          <span>Live-Vorschau (@manduo/sdk)</span>
          <Badge variant="outline">{fields.length} Felder</Badge>
        </div>
        <div className="flex items-center gap-1">
          <Button
            type="button"
            size="sm"
            variant={viewport === "desktop" ? "default" : "outline"}
            className="h-7 px-2 text-xs"
            onClick={() => setViewport("desktop")}
          >
            <MonitorIcon aria-hidden className="size-3.5" />
            Desktop
          </Button>
          <Button
            type="button"
            size="sm"
            variant={viewport === "mobile" ? "default" : "outline"}
            className="h-7 px-2 text-xs"
            onClick={() => setViewport("mobile")}
          >
            <SmartphoneIcon aria-hidden className="size-3.5" />
            Mobil
          </Button>
        </div>
      </div>

      <div className="rounded-xl border bg-muted/35 p-4">
        <div
          className={`mx-auto rounded-xl border bg-card p-6 shadow-sm transition-all ${
            viewport === "mobile" ? "max-w-[360px]" : "w-full"
          }`}
        >
          {title && <h3 className="text-lg font-semibold">{title}</h3>}
          {description && (
            <p className="mt-1 text-xs text-muted-foreground">{description}</p>
          )}

          {/* eslint-disable-next-line jsx-a11y/no-static-element-interactions -- Mausabkürzung bzw. Tastenweiche; Tastatur wählt Felder über die Feldliste */}
          <div
            className="mt-5 flex flex-col gap-4"
            onKeyDown={(e) => {
              if (
                e.key === "Enter" &&
                (e.target as HTMLElement).tagName !== "TEXTAREA"
              ) {
                e.preventDefault()
              }
            }}
          >
            {fields.map((field, idx) => {
              const active = selectedIndex === idx
              return (
                // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Mausabkürzung bzw. Tastenweiche; Tastatur wählt Felder über die Feldliste
                <div
                  key={`${field.key}-${idx}`}
                  onClick={() => onSelectField?.(idx)}
                  className={`-m-2 rounded-lg p-2 transition-colors ${
                    onSelectField ? "cursor-pointer hover:bg-muted/40" : ""
                  } ${active ? "bg-primary/5 ring-2 ring-primary/40" : ""}`}
                >
                  {field.type === "checkbox" || field.type === "consent" ? (
                    <label className="flex items-start gap-2.5 text-xs leading-relaxed">
                      <Checkbox className="mt-0.5" tabIndex={-1} />
                      <span>
                        {field.label || "Einwilligung"}
                        {field.required && (
                          <span aria-hidden className="ml-0.5 text-destructive">
                            *
                          </span>
                        )}
                      </span>
                    </label>
                  ) : field.type === "radio" ? (
                    <fieldset className="flex flex-col gap-1.5">
                      <legend className="text-xs font-medium">
                        {field.label || "Auswahl"}
                        {field.required && (
                          <span aria-hidden className="ml-0.5 text-destructive">
                            *
                          </span>
                        )}
                      </legend>
                      <div className="flex flex-wrap gap-3 pt-1">
                        {(field.options?.length
                          ? field.options
                          : ["Option 1", "Option 2"]
                        ).map((opt) => (
                          <label
                            key={opt}
                            className="flex items-center gap-1.5 text-xs"
                          >
                            <input
                              type="radio"
                              name={`preview_${field.key}`}
                              value={opt}
                            />
                            <span>{opt}</span>
                          </label>
                        ))}
                      </div>
                    </fieldset>
                  ) : (
                    <div className="flex flex-col gap-1.5">
                      <span className="text-xs font-medium">
                        {field.label || "Feld"}
                        {field.required && (
                          <span aria-hidden className="ml-0.5 text-destructive">
                            *
                          </span>
                        )}
                      </span>
                      {field.type === "textarea" ? (
                        <textarea
                          rows={3}
                          placeholder={field.placeholder || ""}
                          className="w-full rounded-md border bg-background px-3 py-2 text-xs"
                        />
                      ) : field.type === "select" ? (
                        <OptionSelect className="w-full">
                          <option value="">Bitte wählen …</option>
                          {(field.options ?? []).map((opt) => (
                            <option key={opt} value={opt}>
                              {opt}
                            </option>
                          ))}
                        </OptionSelect>
                      ) : field.type === "date" ? (
                        <DateInput
                          aria-label={field.label || "Datum"}
                          placeholder={field.placeholder || undefined}
                          className="h-9 text-xs"
                        />
                      ) : (
                        <Input
                          type={field.type}
                          placeholder={field.placeholder || ""}
                          className="h-9 text-xs"
                        />
                      )}
                    </div>
                  )}
                </div>
              )
            })}

            {simulatedSuccess && (
              <div className="flex items-center gap-2 rounded-md border border-border bg-muted px-3 py-2 text-xs text-foreground dark:text-muted-foreground">
                <CheckCircle2Icon aria-hidden className="size-4 shrink-0" />
                <span>
                  {successMessage ||
                    "Vielen Dank! Deine Anfrage ist bei uns eingegangen."}
                </span>
              </div>
            )}

            <Button
              type="button"
              className="mt-1 w-full"
              onClick={() => {
                setSimulatedSuccess(true)
                setTimeout(() => setSimulatedSuccess(false), 3500)
              }}
            >
              {submitLabel || "Anfrage absenden"}
            </Button>
          </div>
        </div>
      </div>
    </div>
  )
}

/**
 * Vollwertiger Visual Form Builder mit Baustein-Palette, Drag & Drop,
 * Inline-Feld-Inspektor und 1:1 Live-Vorschau.
 */
export function VisualFormBuilder({
  form,
  tenantSlug,
  writable,
}: {
  form: WebForm
  tenantSlug: string
  writable: boolean
}) {
  const [title, setTitle] = React.useState(form.title)
  const [slug, setSlug] = React.useState(form.slug)
  const [description, setDescription] = React.useState(form.description)
  const [submitLabel, setSubmitLabel] = React.useState(form.submitLabel)
  const [successMessage, setSuccessMessage] = React.useState(
    form.successMessage
  )
  const [redirectUrl, setRedirectUrl] = React.useState(form.redirectUrl)
  const [fields, setFields] = React.useState<WebFormField[]>(
    form.fields.length ? form.fields : DEFAULT_FORM_FIELDS
  )
  const [selectedIdx, setSelectedIdx] = React.useState(0)
  const [dragIdx, setDragIdx] = React.useState<number | null>(null)

  const selected = fields[selectedIdx] ?? fields[0] ?? null

  const addFromPalette = (item: (typeof PALETTE)[number]) => {
    const baseKey = item.type === "consent" ? "privacy" : item.type
    let key = baseKey
    let n = 1
    const existing = new Set(fields.map((f) => f.key))
    while (existing.has(key)) {
      n++
      key = `${baseKey}_${n}`
    }
    const nextField: WebFormField = {
      key,
      label: item.defaultLabel,
      type: item.type,
      required: item.type === "consent",
      placeholder: item.defaultPlaceholder,
      options: item.defaultOptions,
    }
    setFields((prev) => {
      const next = [...prev, nextField]
      setSelectedIdx(next.length - 1)
      return next
    })
  }

  const updateField = (idx: number, patch: Partial<WebFormField>) => {
    setFields((prev) =>
      prev.map((item, i) => (i === idx ? { ...item, ...patch } : item))
    )
  }

  const moveField = (from: number, to: number) => {
    if (to < 0 || to >= fields.length || from === to) return
    setFields((prev) => {
      const next = [...prev]
      const [moved] = next.splice(from, 1)
      next.splice(to, 0, moved)
      return next
    })
    setSelectedIdx(to)
  }

  const duplicateField = (idx: number) => {
    const src = fields[idx]
    if (!src) return
    const copy: WebFormField = {
      ...src,
      key: `${src.key}_kopie`,
      label: `${src.label} (Kopie)`,
    }
    setFields((prev) => {
      const next = [...prev]
      next.splice(idx + 1, 0, copy)
      return next
    })
    setSelectedIdx(idx + 1)
  }

  const removeField = (idx: number) => {
    if (fields.length <= 1) return
    setFields((prev) => prev.filter((_, i) => i !== idx))
    setSelectedIdx((cur) => Math.max(0, Math.min(cur, fields.length - 2)))
  }

  return (
    <ActionForm
      action={saveWebForm.bind(null, form.id)}
      submit={writable ? "Formular & Schema speichern" : undefined}
    >
      <input type="hidden" name="fieldsJson" value={JSON.stringify(fields)} />

      <div className="grid gap-6 xl:grid-cols-[220px_minmax(0,1fr)_minmax(0,440px)]">
        {/* 1. Baustein-Palette */}
        <div className="flex flex-col gap-3 rounded-xl border bg-card p-4">
          <div>
            <h3 className="text-sm font-semibold">Bausteine</h3>
            <p className="text-xs text-muted-foreground">
              Klicken, um ein Feld in den Canvas einzufügen.
            </p>
          </div>
          <div className="grid grid-cols-2 gap-2 xl:grid-cols-1">
            {PALETTE.map((item) => {
              const Icon = item.icon
              return (
                <button
                  key={item.type}
                  type="button"
                  disabled={!writable}
                  onClick={() => addFromPalette(item)}
                  className="flex items-center gap-2 rounded-lg border bg-background px-3 py-2 text-left text-xs font-medium transition-colors hover:border-primary hover:bg-primary/5 disabled:opacity-50"
                >
                  <Icon
                    aria-hidden
                    className="size-3.5 shrink-0 text-primary"
                  />
                  <span className="truncate">{item.label}</span>
                </button>
              )
            })}
          </div>
        </div>

        {/* 2. Drag-&-Drop Canvas + Inspektor + Grundeinstellungen */}
        <div className="flex flex-col gap-5">
          {/* Canvas-Liste */}
          <div className="rounded-xl border bg-card p-4">
            <div className="mb-3 flex items-center justify-between">
              <div>
                <h3 className="text-sm font-semibold">
                  Formular-Aufbau ({fields.length} Felder)
                </h3>
                <p className="text-xs text-muted-foreground">
                  Ziehe Felder per Drag &amp; Drop in die gewünschte Reihenfolge
                  und klicke auf ein Feld zum Bearbeiten.
                </p>
              </div>
            </div>

            <div className="flex flex-col gap-2">
              {fields.map((field, idx) => {
                const isSelected = idx === selectedIdx
                return (
                  <div
                    key={`${field.key}-${idx}`}
                    draggable={writable}
                    onDragStart={() => setDragIdx(idx)}
                    onDragOver={(e) => {
                      e.preventDefault()
                    }}
                    onDrop={() => {
                      if (dragIdx !== null && dragIdx !== idx) {
                        moveField(dragIdx, idx)
                      }
                      setDragIdx(null)
                    }}
                    onDragEnd={() => setDragIdx(null)}
                    className={`relative flex items-center gap-2 rounded-lg border px-3 py-2.5 text-xs transition-colors ${
                      isSelected
                        ? "border-primary bg-primary/5 ring-1 ring-primary/30"
                        : "bg-background hover:bg-muted/40"
                    }`}
                  >
                    <GripVerticalIcon
                      aria-hidden
                      className="relative z-10 size-4 shrink-0 cursor-grab text-muted-foreground"
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        {/* Die ganze Zeile ist per Klick wählbar, per Tastatur über diesen Knopf. */}
                        <button
                          type="button"
                          aria-pressed={isSelected}
                          onClick={() => setSelectedIdx(idx)}
                          className="cursor-pointer truncate rounded-sm text-left font-medium outline-none after:absolute after:inset-0 after:rounded-lg after:content-[''] focus-visible:after:ring-2 focus-visible:after:ring-ring"
                        >
                          {field.label || "Unbenanntes Feld"}
                        </button>
                        {field.required && (
                          <Badge variant="outline" className="text-[10px]">
                            Pflicht
                          </Badge>
                        )}
                        {field.mapTo && (
                          <Badge variant="secondary" className="text-[10px]">
                            → {field.mapTo}
                          </Badge>
                        )}
                      </div>
                      <div className="font-mono text-[11px] text-muted-foreground">
                        {field.key} · {field.type}
                      </div>
                    </div>
                    {writable && (
                      <div className="relative z-10 flex items-center gap-0.5">
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`${field.label || "Feld"} nach oben`}
                          disabled={idx === 0}
                          onClick={() => moveField(idx, idx - 1)}
                        >
                          <ArrowUpIcon aria-hidden className="size-3.5" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`${field.label || "Feld"} nach unten`}
                          disabled={idx === fields.length - 1}
                          onClick={() => moveField(idx, idx + 1)}
                        >
                          <ArrowDownIcon aria-hidden className="size-3.5" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`${field.label || "Feld"} duplizieren`}
                          onClick={() => duplicateField(idx)}
                        >
                          <CopyIcon aria-hidden className="size-3.5" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`${field.label || "Feld"} löschen`}
                          disabled={fields.length <= 1}
                          onClick={() => removeField(idx)}
                        >
                          <Trash2Icon
                            aria-hidden
                            className="size-3.5 text-destructive"
                          />
                        </Button>
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          </div>

          {/* Eigenschaften des ausgewählten Felds */}
          {selected && (
            <div className="rounded-xl border bg-card p-4">
              <h3 className="mb-3 text-sm font-semibold">
                Feld-Eigenschaften: {selected.label || selected.key}
              </h3>
              <div className="grid gap-3 md:grid-cols-2">
                <label className="flex flex-col gap-1 text-xs">
                  <span className="font-medium">Bezeichnung (Label)</span>
                  <Input
                    value={selected.label}
                    disabled={!writable}
                    onChange={(e) =>
                      updateField(selectedIdx, { label: e.target.value })
                    }
                  />
                </label>
                <label className="flex flex-col gap-1 text-xs">
                  <span className="font-medium">Feldschlüssel (API-Key)</span>
                  <Input
                    className="font-mono text-xs"
                    value={selected.key}
                    disabled={!writable}
                    onChange={(e) =>
                      updateField(selectedIdx, { key: e.target.value })
                    }
                  />
                </label>
                <label className="flex flex-col gap-1 text-xs">
                  <span className="font-medium">Feldtyp</span>
                  <OptionSelect
                    value={selected.type}
                    disabled={!writable}
                    onValueChange={(value) =>
                      updateField(selectedIdx, {
                        type: value as WebFormField["type"],
                      })
                    }
                    className="w-full"
                  >
                    {PALETTE.map((p) => (
                      <option key={p.type} value={p.type}>
                        {p.label}
                      </option>
                    ))}
                  </OptionSelect>
                </label>
                <label className="flex flex-col gap-1 text-xs">
                  <span className="font-medium">Manduo-Anfrage-Zuordnung</span>
                  <OptionSelect
                    value={selected.mapTo ?? ""}
                    disabled={!writable}
                    onValueChange={(value) =>
                      updateField(selectedIdx, {
                        mapTo: value as WebFormField["mapTo"],
                      })
                    }
                    className="w-full"
                  >
                    <option value="">Ohne Mapping (nur Zusatzdaten)</option>
                    <option value="name">→ Kunden-/Kontaktname</option>
                    <option value="email">→ E-Mail-Adresse</option>
                    <option value="phone">→ Telefonnummer</option>
                    <option value="company">→ Unternehmen</option>
                    <option value="subject">→ Anfrage-Betreff</option>
                    <option value="message">→ Anfrage-Nachricht</option>
                  </OptionSelect>
                </label>
                <label className="flex flex-col gap-1 text-xs md:col-span-2">
                  <span className="font-medium">Platzhalter (optional)</span>
                  <Input
                    value={selected.placeholder ?? ""}
                    disabled={!writable}
                    placeholder="Hilfetext im leeren Feld …"
                    onChange={(e) =>
                      updateField(selectedIdx, { placeholder: e.target.value })
                    }
                  />
                </label>
                {(selected.type === "select" || selected.type === "radio") && (
                  <label className="flex flex-col gap-1 text-xs md:col-span-2">
                    <span className="font-medium">
                      Auswahloptionen (kommagetrennt)
                    </span>
                    <Input
                      value={(selected.options ?? []).join(", ")}
                      disabled={!writable}
                      placeholder="Website, Web-App, Beratung"
                      onChange={(e) =>
                        updateField(selectedIdx, {
                          options: e.target.value
                            .split(",")
                            .map((s) => s.trim())
                            .filter(Boolean),
                        })
                      }
                    />
                  </label>
                )}
                <label className="flex items-center gap-2 pt-1 text-xs font-medium md:col-span-2">
                  <input
                    type="checkbox"
                    checked={Boolean(selected.required)}
                    disabled={!writable}
                    onChange={(e) =>
                      updateField(selectedIdx, { required: e.target.checked })
                    }
                  />
                  Pflichtfeld (server- und clientseitig geprüft)
                </label>
              </div>
            </div>
          )}

          {/* Allgemeine Formular-Einstellungen */}
          <div className="rounded-xl border bg-card p-4">
            <h3 className="mb-3 text-sm font-semibold">
              Formular-Einstellungen
            </h3>
            <div className="grid gap-4 md:grid-cols-2">
              <TextField
                name="title"
                label="Formulartitel"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                required
                disabled={!writable}
              />
              <TextField
                name="slug"
                label="URL-Slug (SDK)"
                value={slug}
                onChange={(e) => setSlug(e.target.value)}
                hint={`/v1/public/forms/${tenantSlug}/${slug || "..."}`}
                required
                disabled={!writable}
              />
              <TextField
                name="submitLabel"
                label="Button-Beschriftung"
                value={submitLabel}
                onChange={(e) => setSubmitLabel(e.target.value)}
                disabled={!writable}
              />
              <TextField
                name="redirectUrl"
                label="Weiterleitungs-URL (optional)"
                value={redirectUrl}
                onChange={(e) => setRedirectUrl(e.target.value)}
                disabled={!writable}
              />
            </div>
            <div className="mt-4 flex flex-col gap-4">
              <TextAreaField
                name="description"
                label="Beschreibung (optional)"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                disabled={!writable}
              />
              <TextField
                name="successMessage"
                label="Erfolgsmeldung nach Absenden"
                value={successMessage}
                onChange={(e) => setSuccessMessage(e.target.value)}
                disabled={!writable}
              />
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  name="createRequest"
                  defaultChecked={form.createRequest}
                  disabled={!writable}
                />
                <span>
                  Einsendungen als Anfrage zu einem Kontakt in Manduo anlegen
                </span>
              </label>
            </div>
          </div>
        </div>

        {/* 3. Rechte Spalte: Sticky 1:1 Live-Vorschau */}
        <div className="xl:sticky xl:top-6 xl:self-start">
          <FormLivePreview
            title={title}
            description={description}
            submitLabel={submitLabel}
            successMessage={successMessage}
            fields={fields}
            selectedIndex={selectedIdx}
            onSelectField={(idx) => setSelectedIdx(idx)}
          />
        </div>
      </div>
    </ActionForm>
  )
}
