"use client"

import * as React from "react"

import { createProject } from "./actions"
import { QuoteField } from "./quote-field"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField, TextField } from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import type { ExternalQuote } from "@/lib/api"

export function ProjectDialog({
  customers,
  quotes,
}: {
  customers: { id: string; name: string }[]
  /** Enthält die sevDesk-Angebote, die hier mit einem Projekt verknüpft werden können. */
  quotes: ExternalQuote[]
}) {
  const [customer, setCustomer] = React.useState("")
  return (
    <CreateDialog
      trigger="Neues Projekt"
      title="Neues Projekt"
      description="Mit oder ohne Angebot."
      action={createProject}
      submit="Anlegen"
    >
      <IdempotencyKey />
      <SelectField
        name="customerId"
        label="Kunde"
        value={customer}
        onValueChange={(value) => setCustomer(value)}
        required
      >
        <option value="">Bitte wählen</option>
        {customers.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </SelectField>
      {quotes.length > 0 && customer && (
        <QuoteField quotes={quotes} customer={customer} />
      )}
      <TextField name="title" label="Titel" required />
      <SelectField
        name="billing"
        label="Abrechnung"
        hint="Später nicht änderbar. Nur bei Stundenabrechnung sieht der Kunde Zeiten."
      >
        <option value="fixed">Festpreis</option>
        <option value="hourly">Stundenabrechnung</option>
      </SelectField>
    </CreateDialog>
  )
}
