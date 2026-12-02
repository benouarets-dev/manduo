"use client"

import * as React from "react"

import { setDocumentAccess } from "./actions"
import { useFormState } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField } from "@/components/field"
import type { DocumentAccess } from "@/lib/api"

function AccessFields({ access }: { access: DocumentAccess }) {
  const [visibility, setVisibility] = React.useState(access.visibility)
  const { errors } = useFormState()
  return (
    <>
      <SelectField
        name="visibility"
        label="Sichtbarkeit"
        value={visibility}
        onValueChange={(value) =>
          setVisibility(value as DocumentAccess["visibility"])
        }
      >
        <option value="internal">Nur intern</option>
        <option value="customer">Gesamter Kunde</option>
        <option value="contacts">Ausgewählte Kontakte</option>
      </SelectField>
      {visibility === "contacts" && (
        <fieldset className="space-y-2">
          <legend className="mb-2 text-sm font-medium">
            Kontakte mit aktivem Portalzugang
          </legend>
          {access.contacts.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              Dieser Kunde hat keine aktiven Portalzugänge.
            </p>
          ) : (
            <div className="max-h-56 space-y-1 overflow-y-auto">
              {access.contacts.map((contact) => (
                <label
                  key={contact.id}
                  className="flex items-center gap-3 rounded-md p-2 hover:bg-muted"
                >
                  <input
                    type="checkbox"
                    name="contactIds"
                    value={contact.id}
                    defaultChecked={contact.selected}
                    className="size-4 accent-primary"
                  />
                  <span className="text-sm">{contact.name}</span>
                </label>
              ))}
            </div>
          )}
          {errors?.contactIds && (
            <p role="alert" className="text-sm text-destructive">
              {errors.contactIds}
            </p>
          )}
        </fieldset>
      )}
    </>
  )
}

export function DocumentAccessDialog({
  id,
  access,
}: {
  id: string
  access: DocumentAccess
}) {
  return (
    <CreateDialog
      trigger="Freigabe bearbeiten"
      title="Dokumentfreigabe"
      description="Die Freigabe gilt für alle Versionen dieses Dokuments."
      action={setDocumentAccess.bind(null, id)}
      submit="Speichern"
    >
      <AccessFields access={access} />
    </CreateDialog>
  )
}
