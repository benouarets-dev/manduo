"use client"

import { ArrowDownIcon, ArrowUpIcon, PlusIcon, Trash2Icon } from "lucide-react"
import * as React from "react"

import { saveCMSCollection } from "@/components/cms/actions"
import { CreateDialog } from "@/components/create-dialog"
import { CheckboxField, TextField } from "@/components/field"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import type { CMSCollection } from "@/lib/api"
import { OptionSelect } from "@/components/ui/option-select"

type SchemaField = CMSCollection["fields"][number]

export function CollectionDialog({
  collection,
}: {
  collection?: CMSCollection
}) {
  const [fields, setFields] = React.useState<SchemaField[]>(
    collection?.fields ?? [
      { key: "untertitel", label: "Untertitel", type: "text", required: false },
    ]
  )

  const addField = () => {
    setFields((prev) => [
      ...prev,
      {
        key: `feld_${prev.length + 1}`,
        label: `Eigenes Feld ${prev.length + 1}`,
        type: "text",
        required: false,
      },
    ])
  }

  const updateField = (idx: number, patch: Partial<SchemaField>) => {
    setFields((prev) =>
      prev.map((item, i) => (i === idx ? { ...item, ...patch } : item))
    )
  }

  const moveField = (idx: number, dir: -1 | 1) => {
    setFields((prev) => {
      const target = idx + dir
      if (target < 0 || target >= prev.length) return prev
      const next = [...prev]
      ;[next[idx], next[target]] = [next[target], next[idx]]
      return next
    })
  }

  const removeField = (idx: number) => {
    setFields((prev) => prev.filter((_, i) => i !== idx))
  }

  return (
    <CreateDialog
      compact
      outline={Boolean(collection)}
      trigger={collection ? "Felder bearbeiten" : "Inhaltsmodell anlegen"}
      title={
        collection
          ? `Inhaltsmodell „${collection.name}“ & Felder bearbeiten`
          : "Neues modulares Inhaltsmodell (Collection)"
      }
      description="Definiere beliebige eigene Felder (Text, Zahl, Auswahl, Datum, Bild, URL, Ja/Nein), die in jedem Eintrag dieses Inhaltsmodells gepflegt und über die API/SDK ausgeliefert werden."
      action={saveCMSCollection.bind(null, collection?.id ?? null)}
      submit={
        collection ? "Modell & Felder speichern" : "Inhaltsmodell anlegen"
      }
    >
      <input type="hidden" name="fieldsJson" value={JSON.stringify(fields)} />
      {collection && (
        <input type="hidden" name="slug" value={collection.slug} />
      )}

      <div className="grid gap-4 md:grid-cols-2">
        <TextField
          name="name"
          label="Name (Plural)"
          defaultValue={collection?.name ?? ""}
          placeholder="z. B. Leistungen, FAQ, Team, Produkte"
          required
        />
        {!collection && (
          <TextField
            name="slug"
            label="API-Slug"
            placeholder="z. B. leistungen"
            required
          />
        )}
        <TextField
          name="singularName"
          label="Einzahl (optional)"
          defaultValue={collection?.singularName ?? ""}
          placeholder="z. B. Leistung"
        />
        <TextField
          name="description"
          label="Beschreibung"
          defaultValue={collection?.description ?? ""}
          placeholder="Wofür wird dieses Inhaltsmodell genutzt?"
        />
      </div>

      <CheckboxField
        name="hasRss"
        label="RSS-2.0-Feed aktivieren (/rss.xml)"
        defaultChecked={collection ? collection.hasRss : true}
      />

      <div className="mt-2 flex flex-col gap-3 rounded-lg border bg-muted/20 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-sm font-semibold">
              Eigene Felder ({fields.length})
            </h3>
            <p className="text-xs text-muted-foreground">
              Diese Felder erscheinen automatisch im Editor jedes Eintrags und
              im JSON-Objekt <code className="font-mono">entry.fields</code>.
            </p>
          </div>
          <Button type="button" variant="outline" size="sm" onClick={addField}>
            <PlusIcon aria-hidden className="size-4" />
            Feld hinzufügen
          </Button>
        </div>

        {fields.length === 0 ? (
          <p className="py-4 text-center text-xs text-muted-foreground">
            Noch keine eigenen Felder definiert. Klicke auf „Feld hinzufügen“.
          </p>
        ) : (
          <div className="flex flex-col gap-2.5">
            {fields.map((field, idx) => (
              <div
                key={idx}
                className="grid gap-2 rounded-md border bg-card p-3 md:grid-cols-12"
              >
                <Input
                  aria-label="Feldschlüssel"
                  value={field.key}
                  onChange={(e) => updateField(idx, { key: e.target.value })}
                  placeholder="z. B. preis"
                  className="font-mono text-xs md:col-span-3"
                />
                <Input
                  aria-label="Bezeichnung"
                  value={field.label}
                  onChange={(e) => updateField(idx, { label: e.target.value })}
                  placeholder="Bezeichnung"
                  className="md:col-span-3"
                />
                <OptionSelect
                  aria-label="Feldtyp"
                  value={field.type}
                  onValueChange={(value) =>
                    updateField(idx, {
                      type: value as SchemaField["type"],
                    })
                  }
                  className="w-full md:col-span-3"
                >
                  <option value="text">Text (einzeilig)</option>
                  <option value="textarea">Text (mehrzeilig)</option>
                  <option value="markdown">Markdown</option>
                  <option value="number">Zahl</option>
                  <option value="boolean">Ja / Nein (Checkbox)</option>
                  <option value="date">Datum</option>
                  <option value="url">Link / URL</option>
                  <option value="image">Bild-URL</option>
                  <option value="select">Auswahl (Select)</option>
                </OptionSelect>
                <label className="flex items-center gap-1.5 text-xs md:col-span-1">
                  <input
                    type="checkbox"
                    checked={Boolean(field.required)}
                    onChange={(e) =>
                      updateField(idx, { required: e.target.checked })
                    }
                  />
                  Pflicht
                </label>
                <div className="flex items-center justify-end gap-0.5 md:col-span-2">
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
                  >
                    <Trash2Icon
                      aria-hidden
                      className="size-3.5 text-destructive"
                    />
                  </Button>
                </div>

                {field.type === "select" && (
                  <Input
                    aria-label="Auswahloptionen"
                    value={(field.options ?? []).join(", ")}
                    onChange={(e) =>
                      updateField(idx, {
                        options: e.target.value
                          .split(",")
                          .map((o) => o.trim())
                          .filter(Boolean),
                      })
                    }
                    placeholder="Optionen kommagetrennt (z. B. Starter, Pro, Enterprise)"
                    className="md:col-span-12"
                  />
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </CreateDialog>
  )
}
