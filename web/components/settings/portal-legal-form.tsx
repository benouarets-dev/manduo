"use client"

import { useState } from "react"

import { ActionForm } from "@/components/action-form"
import { TextAreaField, TextField } from "@/components/field"
import { portalLegalLabels } from "@/components/legal/portal-legal-kinds"
import { SelectMenuField } from "@/components/select-menu-field"
import { savePortalLegalText } from "@/components/settings/portal-legal-actions"
import { Field, FieldLabel } from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"
import type { PortalLegalText } from "@/lib/api"

export function PortalLegalForm({
  kind,
  saved,
}: {
  kind: PortalLegalText["kind"]
  saved?: PortalLegalText
}) {
  const [source, setSource] = useState(saved?.url ? "link" : "markdown")
  const [content, setContent] = useState(saved?.content ?? "")
  const [url, setUrl] = useState(saved?.url ?? "")
  const [showOnBooking, setShowOnBooking] = useState(
    saved?.showOnBooking ?? false
  )
  const label = portalLegalLabels[kind]
  const id = `portal-legal-${kind}`

  return (
    <ActionForm
      action={savePortalLegalText.bind(null, kind)}
      submit={`${label} speichern`}
      className="space-y-4 rounded-xl border bg-card p-4"
    >
      {kind !== "imprint" && (
        <SelectMenuField
          name="source"
          label="Quelle"
          options={[
            ["markdown", "Markdown"],
            ["link", "Vorhandene Seite verlinken"],
          ]}
          value={source}
          onValueChange={setSource}
        />
      )}
      {source === "link" ? (
        <TextField
          name="url"
          id={`${id}-url`}
          label="Adresse der Seite"
          type="url"
          placeholder="https://…"
          maxLength={2048}
          required
          value={url}
          onChange={(event) => setUrl(event.currentTarget.value)}
        />
      ) : (
        <>
          <TextAreaField
            name="content"
            id={id}
            label={label}
            className="min-h-56 font-mono"
            maxLength={20000}
            value={content}
            onChange={(event) => setContent(event.currentTarget.value)}
          />
          <p className="text-xs text-muted-foreground">
            Markdown unterstützt Überschriften (<code>## Titel</code>),
            Fettdruck (<code>**Text**</code>), Listen (<code>- Punkt</code>) und
            Links (<code>[Titel](https://…)</code>).
          </p>
        </>
      )}
      <Field orientation="horizontal">
        <Switch
          id={`${id}-booking`}
          checked={showOnBooking}
          onCheckedChange={setShowOnBooking}
        />
        <FieldLabel htmlFor={`${id}-booking`} className="font-normal">
          Öffentlich auf der Buchungsseite anzeigen
        </FieldLabel>
        <input
          type="hidden"
          name="showOnBooking"
          value={String(showOnBooking)}
        />
      </Field>
    </ActionForm>
  )
}
