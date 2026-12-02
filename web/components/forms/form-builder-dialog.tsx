"use client"

import { ArrowDownIcon, ArrowUpIcon, PlusIcon, Trash2Icon } from "lucide-react"
import * as React from "react"

import { saveWebForm } from "./actions"
import {
  DEFAULT_FORM_FIELDS,
  FormLivePreview,
} from "@/components/forms/visual-form-builder"
import { CreateDialog } from "@/components/create-dialog"
import { CheckboxField, TextAreaField, TextField } from "@/components/field"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import type { WebForm, WebFormField } from "@/lib/api"
import { OptionSelect } from "@/components/ui/option-select"

export function FormBuilderDialog({
  form,
  tenantSlug,
}: {
  form?: WebForm
  tenantSlug: string
}) {
  const [title, setTitle] = React.useState(
    form?.title ?? "Kontakt & Projektanfrage"
  )
  const [description, setDescription] = React.useState(form?.description ?? "")
  const [submitLabel, setSubmitLabel] = React.useState(
    form?.submitLabel ?? "Anfrage absenden"
  )
  const [successMessage, setSuccessMessage] = React.useState(
    form?.successMessage ??
      "Vielen Dank! Deine Anfrage ist bei uns eingegangen."
  )
  const [fields, setFields] = React.useState<WebFormField[]>(
    form?.fields.length ? form.fields : DEFAULT_FORM_FIELDS
  )

  function updateField(index: number, patch: Partial<WebFormField>) {
    setFields((prev) =>
      prev.map((item, i) => (i === index ? { ...item, ...patch } : item))
    )
  }

  function addField() {
    setFields((prev) => [
      ...prev,
      {
        key: `feld_${prev.length + 1}`,
        label: `Neues Feld ${prev.length + 1}`,
        type: "text",
        required: false,
      },
    ])
  }

  function moveField(index: number, dir: -1 | 1) {
    setFields((prev) => {
      const target = index + dir
      if (target < 0 || target >= prev.length) return prev
      const next = [...prev]
      ;[next[index], next[target]] = [next[target], next[index]]
      return next
    })
  }

  function removeField(index: number) {
    setFields((prev) => prev.filter((_, i) => i !== index))
  }

  return (
    <CreateDialog
      compact={Boolean(form)}
      outline={Boolean(form)}
      trigger={form ? "Schnell bearbeiten" : "Formular anlegen"}
      title={
        form ? `Formular „${form.title}“ bearbeiten` : "Neues Website-Formular"
      }
      description="Definiere alle Felder dynamisch mit Live-Vorschau. Deine Website rendert das Formular über @manduo/sdk direkt aus dem ETag-/SWR-Cache."
      action={saveWebForm.bind(null, form?.id ?? null)}
      submit={form ? "Änderungen speichern" : "Formular erstellen"}
      preview={
        <FormLivePreview
          title={title}
          description={description}
          submitLabel={submitLabel}
          successMessage={successMessage}
          fields={fields}
        />
      }
    >
      <input type="hidden" name="fieldsJson" value={JSON.stringify(fields)} />
      <div className="grid gap-4 md:grid-cols-2">
        <TextField
          name="title"
          label="Formulartitel"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          maxLength={120}
          required
        />
        <TextField
          name="slug"
          label="URL-Slug (für SDK)"
          defaultValue={form?.slug ?? "kontakt"}
          hint={`API: /v1/public/forms/${tenantSlug}/<slug>`}
          maxLength={63}
          required
        />
      </div>
      <TextAreaField
        name="description"
        label="Beschreibung (optional)"
        value={description}
        onChange={(e) => setDescription(e.target.value)}
        placeholder="Wird oberhalb des Formulars angezeigt"
      />
      <div className="grid gap-4 md:grid-cols-2">
        <TextField
          name="submitLabel"
          label="Button-Beschriftung"
          value={submitLabel}
          onChange={(e) => setSubmitLabel(e.target.value)}
        />
        <TextField
          name="redirectUrl"
          label="Weiterleitungs-URL nach Absenden (optional)"
          defaultValue={form?.redirectUrl ?? ""}
          placeholder="https://beispiel.de/danke"
        />
      </div>
      <TextField
        name="successMessage"
        label="Erfolgsmeldung"
        value={successMessage}
        onChange={(e) => setSuccessMessage(e.target.value)}
      />
      <CheckboxField
        name="createRequest"
        label="Einsendungen als Anfrage zu einem Kontakt in Manduo anlegen"
        defaultChecked={form ? form.createRequest : true}
      />

      <div className="mt-2 flex flex-col gap-3 rounded-lg border bg-muted/20 p-4">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-sm font-semibold">
              Formularfelder ({fields.length})
            </h3>
            <p className="text-xs text-muted-foreground">
              Reihenfolge, Typ, Pflichtfeld und Zuordnung zur Manduo-Anfrage.
            </p>
          </div>
          <Button type="button" variant="outline" size="sm" onClick={addField}>
            <PlusIcon aria-hidden className="size-4" />
            Feld hinzufügen
          </Button>
        </div>

        <div className="flex flex-col gap-3">
          {fields.map((field, idx) => (
            <div
              key={idx}
              className="grid gap-2 rounded-md border bg-card p-3 md:grid-cols-12"
            >
              <Input
                aria-label="Feldschlüssel"
                value={field.key}
                onChange={(e) => updateField(idx, { key: e.target.value })}
                placeholder="key"
                className="font-mono text-xs md:col-span-2"
              />
              <Input
                aria-label="Feldbezeichnung"
                value={field.label}
                onChange={(e) => updateField(idx, { label: e.target.value })}
                placeholder="Beschriftung"
                className="md:col-span-3"
              />
              <OptionSelect
                aria-label="Feldtyp"
                value={field.type}
                onValueChange={(value) =>
                  updateField(idx, {
                    type: value as WebFormField["type"],
                  })
                }
                className="w-full md:col-span-2"
              >
                <option value="text">Text</option>
                <option value="email">E-Mail</option>
                <option value="tel">Telefon</option>
                <option value="textarea">Mehrzeilig</option>
                <option value="select">Auswahl</option>
                <option value="radio">Radio</option>
                <option value="checkbox">Checkbox</option>
                <option value="consent">DSGVO-Einwilligung</option>
                <option value="date">Datum</option>
                <option value="number">Zahl</option>
              </OptionSelect>
              <OptionSelect
                aria-label="Manduo-Zuordnung"
                value={field.mapTo ?? ""}
                onValueChange={(value) =>
                  updateField(idx, {
                    mapTo: value as WebFormField["mapTo"],
                  })
                }
                className="w-full md:col-span-2"
              >
                <option value="">Ohne Mapping</option>
                <option value="name">→ Name</option>
                <option value="email">→ E-Mail</option>
                <option value="phone">→ Telefon</option>
                <option value="company">→ Unternehmen</option>
                <option value="subject">→ Betreff</option>
                <option value="message">→ Nachricht</option>
              </OptionSelect>
              <label className="flex items-center gap-1.5 text-xs md:col-span-1">
                <input
                  type="checkbox"
                  checked={field.required}
                  onChange={(e) =>
                    updateField(idx, { required: e.target.checked })
                  }
                />
                Pflicht
              </label>
              <div className="flex items-center justify-end gap-1 md:col-span-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Nach oben"
                  onClick={() => moveField(idx, -1)}
                  disabled={idx === 0}
                >
                  <ArrowUpIcon aria-hidden className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Nach unten"
                  onClick={() => moveField(idx, 1)}
                  disabled={idx === fields.length - 1}
                >
                  <ArrowDownIcon aria-hidden className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Feld entfernen"
                  onClick={() => removeField(idx)}
                  disabled={fields.length <= 1}
                >
                  <Trash2Icon
                    aria-hidden
                    className="size-3.5 text-destructive"
                  />
                </Button>
              </div>
              {(field.type === "select" || field.type === "radio") && (
                <Input
                  aria-label="Auswahloptionen kommagetrennt"
                  value={(field.options ?? []).join(", ")}
                  onChange={(e) =>
                    updateField(idx, {
                      options: e.target.value
                        .split(",")
                        .map((o) => o.trim())
                        .filter(Boolean),
                    })
                  }
                  placeholder="Optionen kommagetrennt (z. B. Website, Web-App, Beratung)"
                  className="md:col-span-12"
                />
              )}
            </div>
          ))}
        </div>
      </div>
    </CreateDialog>
  )
}
