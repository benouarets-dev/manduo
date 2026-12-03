"use client"

import * as React from "react"

import { useRowDialog } from "@/components/row-dialogs"

import { CreateDialog, type FormSection } from "@/components/create-dialog"
import { SelectField, TextField } from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import type { Customer, CustomerCreateInput, CustomerInput } from "@/lib/api"
import type { FormState } from "@/lib/form"

type Kind = CustomerInput["kind"]

export function CustomerDialog({
  action,
  customer,
  icon,
  defaultOpen,
  suggestedNumber,
  suggestedType = "customer",
  createLabel = "Neuer Kontakt",
}: {
  action: (state: FormState, form: FormData) => Promise<FormState>
  customer?: Customer
  /** Icon-Schaltfläche in Tabellenzeilen. */
  icon?: React.ReactNode
  defaultOpen?: boolean
  /** Vorläufig vorausgefüllte nächste Kundennummer aus dem Nummernkreis. */
  suggestedNumber?: string
  suggestedType?: CustomerCreateInput["customerType"]
  createLabel?: string
}) {
  const [kind, setKind] = React.useState<Kind>(customer?.kind ?? "organization")
  // Im Zeilenrahmen öffnet das Menü den Dialog, ein eigenes Symbol entfällt.
  const rowDialog = useRowDialog("edit")
  const field = (name: keyof CustomerInput, label: string) => ({
    name,
    label,
    defaultValue: customer?.[name],
  })
  const row = "flex flex-wrap gap-4"

  const sections: FormSection[] = [
    {
      value: "general",
      label: "Allgemein",
      content: (
        <>
          {customer ? (
            <input type="hidden" name="kind" value={kind} />
          ) : (
            <>
              <IdempotencyKey />
              <SelectField
                name="kind"
                label="Kontaktart"
                hint="Organisationen sind auch Freiberufler, Vereine und Behörden."
                value={kind}
                onValueChange={(value) => setKind(value as Kind)}
              >
                <option value="organization">Organisation (B2B)</option>
                <option value="person">Privatperson</option>
              </SelectField>
              <SelectField
                name="customerType"
                label="Beziehung"
                defaultValue={suggestedType}
              >
                <option value="customer">Kunde</option>
                <option value="supplier">Lieferant</option>
                <option value="lead">Interessent</option>
              </SelectField>
            </>
          )}
          {kind === "organization" ? (
            <TextField {...field("name", "Name der Organisation")} required />
          ) : (
            <div className={row}>
              <TextField {...field("firstName", "Vorname")} required />
              <TextField {...field("lastName", "Nachname")} required />
            </div>
          )}
          <TextField
            {...field("number", "Kundennummer")}
            defaultValue={customer ? customer.number : (suggestedNumber ?? "")}
            placeholder="z. B. KD-2026-1001"
          />
        </>
      ),
    },
    {
      value: "contact",
      label: "Erreichbarkeit",
      content: (
        <div className={row}>
          <TextField {...field("email", "E-Mail")} type="email" />
          <TextField {...field("phone", "Telefon")} type="tel" />
        </div>
      ),
    },
    {
      value: "address",
      label: "Anschrift",
      content: (
        <>
          <TextField {...field("street", "Straße und Hausnummer")} />
          <div className={row}>
            <TextField {...field("postalCode", "PLZ")} />
            <TextField {...field("city", "Ort")} />
          </div>
          <TextField
            {...field("country", "Land")}
            defaultValue={customer?.country ?? "DE"}
            hint="Zweistelliger Ländercode, zum Beispiel DE."
            maxLength={2}
          />
        </>
      ),
    },
  ]
  if (kind === "organization") {
    sections.push({
      value: "tax",
      label: "Steuer und Rechnung",
      content: (
        <>
          <TextField {...field("vatId", "USt-IdNr.")} />
          <TextField
            {...field("leitwegId", "Leitweg-ID")}
            hint="Nur für öffentliche Auftraggeber."
          />
        </>
      ),
    })
  }

  return (
    <CreateDialog
      icon={icon}
      defaultOpen={defaultOpen}
      {...(rowDialog && {
        open: rowDialog.open,
        onOpenChange: rowDialog.onOpenChange,
        hideTrigger: true,
      })}
      compact={!!customer}
      saveAnywhere={!!customer}
      trigger={customer ? "Bearbeiten" : createLabel}
      title={customer ? customer.displayName : createLabel}
      description={
        customer
          ? "Stammdaten ändern."
          : "Lege eine Organisation oder eine Privatperson an."
      }
      action={action}
      submit={customer ? "Speichern" : "Anlegen"}
      sections={sections}
    />
  )
}
