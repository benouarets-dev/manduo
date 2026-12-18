"use client"

import { useLeaveGuard } from "@/components/unsaved-guard"
import { Textarea } from "@/components/ui/textarea"
import { RequiredMark } from "@/components/required-mark"
import { EyeIcon, PencilIcon, PlusIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { ActionForm } from "@/components/action-form"
import { saveCMSEntry } from "@/components/cms/actions"
import { SelectField, DateField, TextField } from "@/components/field"
import { Button } from "@/components/ui/button"
import { DateInput } from "@/components/ui/date-input"
import { Input } from "@/components/ui/input"
import type { CMSCollection, CMSEntry } from "@/lib/api"
import { OptionSelect } from "@/components/ui/option-select"

/** Leichtgewichtige, XSS-sichere Markdown-Vorschau ohne dangerouslySetInnerHTML. */
function MarkdownPreview({ source }: { source: string }) {
  const blocks = source.split(/\n{2,}/).filter((b) => b.trim().length > 0)
  if (blocks.length === 0) {
    return (
      <p className="text-sm text-muted-foreground italic">
        Noch kein Inhalt erfasst.
      </p>
    )
  }
  return (
    <div className="space-y-4 text-sm leading-relaxed">
      {blocks.map((block, idx) => {
        const trimmed = block.trim()
        if (trimmed.startsWith("### ")) {
          return (
            <h4 key={idx} className="text-base font-semibold">
              {trimmed.slice(4)}
            </h4>
          )
        }
        if (trimmed.startsWith("## ")) {
          return (
            <h3 key={idx} className="text-lg font-semibold">
              {trimmed.slice(3)}
            </h3>
          )
        }
        if (trimmed.startsWith("# ")) {
          return (
            <h2 key={idx} className="text-2xl font-bold">
              {trimmed.slice(2)}
            </h2>
          )
        }
        if (trimmed.startsWith("> ")) {
          return (
            <blockquote
              key={idx}
              className="border-l-2 border-primary pl-3 text-muted-foreground italic"
            >
              {trimmed.replace(/^>\s?/gm, "")}
            </blockquote>
          )
        }
        const lines = trimmed.split("\n")
        if (lines.every((l) => /^[-*]\s+/.test(l.trim()))) {
          return (
            <ul key={idx} className="list-disc space-y-1 pl-5">
              {lines.map((l, li) => (
                <li key={li}>{l.trim().replace(/^[-*]\s+/, "")}</li>
              ))}
            </ul>
          )
        }
        return (
          <p key={idx} className="whitespace-pre-line">
            {trimmed}
          </p>
        )
      })}
    </div>
  )
}

export function CMSEntryEditor({
  entry,
  collection,
  writable,
}: {
  entry: CMSEntry
  collection?: CMSCollection | null
  writable: boolean
}) {
  const [dirty, setDirty] = useState(false)
  const leavePrompt = useLeaveGuard(dirty)
  const [body, setBody] = useState(entry.body)
  const [mode, setMode] = useState<"split" | "edit" | "preview">("split")

  const schemaFields = collection?.fields ?? []
  const schemaKeys = new Set(schemaFields.map((f) => f.key))

  const [schemaValues, setSchemaValues] = useState<Record<string, unknown>>(
    () => {
      const init: Record<string, unknown> = {}
      for (const f of schemaFields) {
        init[f.key] =
          entry.fields?.[f.key] ?? (f.type === "boolean" ? false : "")
      }
      return init
    }
  )

  const [extraPairs, setExtraPairs] = useState<
    { key: string; value: string }[]
  >(() =>
    Object.entries(entry.fields ?? {})
      .filter(([k]) => !schemaKeys.has(k))
      .map(([key, val]) => ({
        key,
        value: typeof val === "string" ? val : JSON.stringify(val),
      }))
  )

  const combinedFields: Record<string, unknown> = {}
  for (const f of schemaFields) {
    const raw = schemaValues[f.key]
    if (f.type === "number" && raw !== "" && raw !== undefined) {
      const n = Number(raw)
      combinedFields[f.key] = Number.isFinite(n) ? n : raw
    } else if (f.type === "boolean") {
      combinedFields[f.key] = Boolean(raw)
    } else if (raw !== undefined && raw !== "") {
      combinedFields[f.key] = raw
    }
  }
  for (const pair of extraPairs) {
    const k = pair.key.trim()
    if (k && !(k in combinedFields)) {
      combinedFields[k] = pair.value
    }
  }

  return (
    <ActionForm
      action={saveCMSEntry.bind(null, entry.id)}
      submit={writable ? "Neue Revision speichern" : undefined}
      onSuccess={() => setDirty(false)}
    >
      {leavePrompt}
      {/* Eingaben merken, damit Verlassen der Seite nachfragt. */}
      <div
        className="contents"
        onInputCapture={() => setDirty(true)}
        onChangeCapture={() => setDirty(true)}
      >
        <input type="hidden" name="collectionId" value={entry.collectionId} />
        <input
          type="hidden"
          name="fieldsJson"
          value={JSON.stringify(combinedFields)}
        />

        <div className="grid gap-4 md:grid-cols-2">
          <TextField
            name="title"
            label="Titel"
            defaultValue={entry.title}
            maxLength={200}
            required
            disabled={!writable}
          />
          <TextField
            name="slug"
            label="URL-Slug"
            defaultValue={entry.slug}
            maxLength={120}
            required
            disabled={!writable}
          />
          <SelectField
            name="status"
            label="Status"
            defaultValue={entry.status}
            disabled={!writable}
          >
            <option value="draft">Entwurf</option>
            <option value="published">Veröffentlicht</option>
            <option value="scheduled">Geplant</option>
            <option value="archived">Archiviert</option>
          </SelectField>
          <DateField
            name="publishedAt"
            label="Veröffentlichungsdatum (optional)"
            defaultValue={
              entry.publishedAt ? entry.publishedAt.slice(0, 10) : ""
            }
            disabled={!writable}
          />
          <TextField
            name="category"
            label="Kategorie"
            defaultValue={entry.category}
            disabled={!writable}
          />
          <TextField
            name="tags"
            label="Tags (kommagetrennt)"
            defaultValue={entry.tags.join(", ")}
            disabled={!writable}
          />
          <TextField
            name="authorName"
            label="Autor"
            defaultValue={entry.authorName}
            disabled={!writable}
          />
          <TextField
            name="coverImageUrl"
            label="Titelbild-URL"
            defaultValue={entry.coverImageUrl}
            disabled={!writable}
          />
        </div>

        <TextField
          name="excerpt"
          label="Kurzbeschreibung / Teaser"
          defaultValue={entry.excerpt}
          disabled={!writable}
        />

        {/* Modulare Felder des Inhaltsmodells */}
        {schemaFields.length > 0 && (
          <div className="flex flex-col gap-3 rounded-lg border bg-muted/20 p-4">
            <div>
              <h3 className="text-sm font-semibold">
                Felder aus Inhaltsmodell „{collection?.name}“
              </h3>
              <p className="text-xs text-muted-foreground">
                Typisierte Felder dieser Collection – werden im JSON unter{" "}
                <code className="font-mono">entry.fields</code> ausgeliefert.
              </p>
            </div>
            <div className="grid gap-4 md:grid-cols-2">
              {schemaFields.map((field) => {
                const val = schemaValues[field.key]
                if (field.type === "boolean") {
                  return (
                    <label
                      key={field.key}
                      className="flex items-center gap-2 rounded-md border bg-card px-3 py-2.5 text-sm"
                    >
                      <input
                        type="checkbox"
                        checked={Boolean(val)}
                        disabled={!writable}
                        onChange={(e) =>
                          setSchemaValues((prev) => ({
                            ...prev,
                            [field.key]: e.target.checked,
                          }))
                        }
                      />
                      <span>{field.label}</span>
                      <code
                        aria-hidden
                        className="ml-auto font-mono text-xs text-muted-foreground"
                      >
                        {field.key}
                      </code>
                    </label>
                  )
                }
                if (field.type === "select") {
                  return (
                    <label
                      key={field.key}
                      className="flex flex-col gap-1.5 text-sm"
                    >
                      <span className="font-medium">
                        {field.label}
                        {field.required && <RequiredMark />}
                      </span>
                      <OptionSelect
                        value={String(val ?? "")}
                        aria-required={field.required}
                        disabled={!writable}
                        onValueChange={(value) =>
                          setSchemaValues((prev) => ({
                            ...prev,
                            [field.key]: value,
                          }))
                        }
                        className="w-full"
                      >
                        <option value="">Bitte wählen …</option>
                        {(field.options ?? []).map((opt) => (
                          <option key={opt} value={opt}>
                            {opt}
                          </option>
                        ))}
                      </OptionSelect>
                    </label>
                  )
                }
                if (field.type === "textarea" || field.type === "markdown") {
                  return (
                    <label
                      key={field.key}
                      className="flex flex-col gap-1.5 text-sm md:col-span-2"
                    >
                      <span className="font-medium">
                        {field.label}
                        {field.required && <RequiredMark />}
                      </span>
                      <Textarea
                        rows={3}
                        value={String(val ?? "")}
                        required={field.required}
                        disabled={!writable}
                        onChange={(e) =>
                          setSchemaValues((prev) => ({
                            ...prev,
                            [field.key]: e.target.value,
                          }))
                        }
                        className="min-h-20"
                      />
                    </label>
                  )
                }
                if (field.type === "date") {
                  const id = `cms-field-${field.key}`
                  return (
                    <div
                      key={field.key}
                      className="flex flex-col gap-1.5 text-sm"
                    >
                      <label
                        htmlFor={id}
                        className="flex items-center justify-between font-medium"
                      >
                        <span>
                          {field.label}
                          {field.required && <RequiredMark />}
                        </span>
                        <code
                          aria-hidden
                          className="font-mono text-xs font-normal text-muted-foreground"
                        >
                          {field.key}
                        </code>
                      </label>
                      <DateInput
                        id={id}
                        value={String(val ?? "")}
                        aria-required={field.required}
                        disabled={!writable}
                        onValueChange={(next) =>
                          setSchemaValues((prev) => ({
                            ...prev,
                            [field.key]: next,
                          }))
                        }
                      />
                    </div>
                  )
                }
                const inputType =
                  field.type === "number"
                    ? "number"
                    : field.type === "url" || field.type === "image"
                      ? "url"
                      : "text"
                return (
                  <label
                    key={field.key}
                    className="flex flex-col gap-1.5 text-sm"
                  >
                    <span className="flex items-center justify-between font-medium">
                      <span>
                        {field.label}
                        {field.required && <RequiredMark />}
                      </span>
                      <code
                        aria-hidden
                        className="font-mono text-xs font-normal text-muted-foreground"
                      >
                        {field.key}
                      </code>
                    </span>
                    <Input
                      type={inputType}
                      value={String(val ?? "")}
                      required={field.required}
                      disabled={!writable}
                      onChange={(e) =>
                        setSchemaValues((prev) => ({
                          ...prev,
                          [field.key]: e.target.value,
                        }))
                      }
                    />
                    {field.type === "image" &&
                      typeof val === "string" &&
                      val.startsWith("http") && (
                        /* eslint-disable-next-line @next/next/no-img-element */
                        <img
                          src={val}
                          alt={field.label}
                          loading="lazy"
                          decoding="async"
                          className="mt-1 max-h-24 rounded border object-cover"
                        />
                      )}
                  </label>
                )
              })}
            </div>
          </div>
        )}

        {/* Beliebige eigene Key-Value-Zusatzfelder direkt am Eintrag */}
        <div className="flex flex-col gap-3 rounded-lg border bg-muted/15 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold">
                Eigene Zusatzfelder &amp; Werte ({extraPairs.length})
              </h3>
              <p className="text-xs text-muted-foreground">
                Ergänze beliebige modulare Schlüssel/Wert-Paare direkt für
                diesen Eintrag (z. B. <code className="font-mono">badge</code>,{" "}
                <code className="font-mono">preis</code>,{" "}
                <code className="font-mono">ctaLabel</code>).
              </p>
            </div>
            {writable && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() =>
                  setExtraPairs((prev) => [...prev, { key: "", value: "" }])
                }
              >
                <PlusIcon aria-hidden className="size-4" />
                Eigenes Feld
              </Button>
            )}
          </div>

          {extraPairs.length > 0 && (
            <div className="flex flex-col gap-2">
              {extraPairs.map((pair, idx) => (
                <div
                  key={idx}
                  className="grid gap-2 sm:grid-cols-[1fr_2fr_auto]"
                >
                  <Input
                    aria-label="Feldname"
                    placeholder="Schlüssel (z. B. preis)"
                    className="font-mono text-xs"
                    value={pair.key}
                    disabled={!writable}
                    onChange={(e) =>
                      setExtraPairs((prev) =>
                        prev.map((p, i) =>
                          i === idx ? { ...p, key: e.target.value } : p
                        )
                      )
                    }
                  />
                  <Input
                    aria-label="Feldwert"
                    placeholder="Wert (z. B. ab 490 €)"
                    value={pair.value}
                    disabled={!writable}
                    onChange={(e) =>
                      setExtraPairs((prev) =>
                        prev.map((p, i) =>
                          i === idx ? { ...p, value: e.target.value } : p
                        )
                      )
                    }
                  />
                  {writable && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label="Zusatzfeld entfernen"
                      onClick={() =>
                        setExtraPairs((prev) =>
                          prev.filter((_, i) => i !== idx)
                        )
                      }
                    >
                      <Trash2Icon
                        aria-hidden
                        className="size-3.5 text-destructive"
                      />
                    </Button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Markdown-Editor mit Live-Vorschau */}
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label
              htmlFor="cms-body-editor"
              className="text-sm leading-none font-medium"
            >
              Inhalt (Markdown)
            </label>
            <div className="flex items-center gap-1">
              <Button
                type="button"
                size="sm"
                variant={mode === "edit" ? "default" : "outline"}
                onClick={() => setMode("edit")}
              >
                <PencilIcon aria-hidden className="size-3.5" />
                Editor
              </Button>
              <Button
                type="button"
                size="sm"
                variant={mode === "split" ? "default" : "outline"}
                onClick={() => setMode("split")}
              >
                Geteilt
              </Button>
              <Button
                type="button"
                size="sm"
                variant={mode === "preview" ? "default" : "outline"}
                onClick={() => setMode("preview")}
              >
                <EyeIcon aria-hidden className="size-3.5" />
                Vorschau
              </Button>
            </div>
          </div>

          <div
            className={`grid gap-4 ${mode === "split" ? "lg:grid-cols-2" : "grid-cols-1"}`}
          >
            <Textarea
              id="cms-body-editor"
              name="body"
              value={body}
              onChange={(e) => setBody(e.target.value)}
              rows={16}
              maxLength={50000}
              readOnly={!writable}
              className={`field-sizing-fixed min-h-[340px] p-3 font-mono text-xs leading-relaxed ${
                mode === "preview" ? "hidden" : ""
              }`}
              placeholder="# Überschrift&#10;&#10;Schreibe deinen Inhalt in Markdown …"
            />
            {mode !== "edit" && (
              <div className="min-h-[340px] rounded-md border bg-muted/20 p-4">
                <div className="mb-2 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                  Live-Vorschau
                </div>
                <MarkdownPreview source={body} />
              </div>
            )}
          </div>
        </div>

        <div className="grid gap-4 pt-2 md:grid-cols-2">
          <TextField
            name="seoTitle"
            label="SEO-Titel (optional)"
            defaultValue={entry.seoTitle}
            disabled={!writable}
          />
          <TextField
            name="seoDescription"
            label="SEO-Beschreibung (optional)"
            defaultValue={entry.seoDescription}
            disabled={!writable}
          />
        </div>
      </div>
    </ActionForm>
  )
}
