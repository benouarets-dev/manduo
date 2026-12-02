"use client"

import { FileSignatureIcon } from "lucide-react"
import * as React from "react"

import { CreateDialog } from "@/components/create-dialog"
import {
  CheckboxField,
  DateField,
  SelectField,
  TextField,
} from "@/components/field"

import { contractSignerSuggestion, createContractFromTemplate } from "./actions"
import type { ContractVariable } from "./contract-placeholders"

function todayISO() {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`
}

/**
 * Erzeugt aus einem Mustervertrag den Vertrag für einen Kunden: Platzhalter „vor dem Versand“
 * werden hier gefüllt, Felder „beim Signieren“ füllt der Kunde selbst aus.
 */
export function ContractFromTemplateDialog({
  templateId,
  title,
  variables,
  customers,
}: {
  templateId: string
  title: string
  variables: ContractVariable[]
  customers: { id: string; name: string }[]
}) {
  const [customerId, setCustomerId] = React.useState("")
  const [send, setSend] = React.useState(true)
  const [signer, setSigner] = React.useState({ name: "", email: "" })
  const senderVars = variables.filter((v) => v.fillBy === "sender")
  const signerVars = variables.filter((v) => v.fillBy === "signer")

  React.useEffect(() => {
    let active = true
    void contractSignerSuggestion(customerId).then((s) => {
      if (active) setSigner(s ?? { name: "", email: "" })
    })
    return () => {
      active = false
    }
  }, [customerId])

  return (
    <CreateDialog
      icon={<FileSignatureIcon />}
      trigger="Vertrag aus Muster erstellen"
      title={`Vertrag aus „${title}“`}
      description="Legt einen eigenen Vertrag für den Kunden an. Die Vertragsnummer wird automatisch vergeben, wenn du keine einträgst."
      action={createContractFromTemplate.bind(null, templateId)}
      submit={send ? "Erstellen und zum Signieren senden" : "Vertrag erstellen"}
    >
      <SelectField
        name="customerId"
        label="Kunde"
        required
        value={customerId}
        onValueChange={setCustomerId}
      >
        <option value="">Kunde wählen …</option>
        {customers.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </SelectField>
      <TextField name="name" label="Dokumentname" defaultValue={title} />
      <div className="flex flex-wrap gap-3">
        <TextField
          name="contractNumber"
          label="Vertrags-Nr."
          placeholder="automatisch"
        />
        <DateField
          name="contractDate"
          label="Vertragsdatum"
          defaultValue={todayISO()}
        />
      </div>
      <div className="flex flex-wrap gap-3">
        <DateField name="effectiveDate" label="Beginn (optional)" />
        <DateField name="validUntil" label="Befristet bis (optional)" />
      </div>
      {senderVars.map((v) => (
        <TextField
          key={v.key}
          name={`value.${v.key}`}
          label={v.label}
          hint={`Ersetzt {{${v.key}}} im Vertrag.`}
          defaultValue={v.value}
          required
          maxLength={500}
        />
      ))}
      {signerVars.length > 0 && (
        <p className="text-xs text-muted-foreground">
          Beim Signieren trägt der Kunde selbst ein:{" "}
          {signerVars.map((v) => v.label).join(", ")}.
        </p>
      )}
      <CheckboxField
        name="send"
        label="Direkt zum Signieren an den Kunden senden"
        checked={send}
        onCheckedChange={setSend}
      />
      {send && (
        <div className="flex flex-wrap gap-3">
          <TextField
            key={`n-${signer.name}`}
            name="signerName"
            label="Name der unterzeichnenden Person"
            defaultValue={signer.name}
            required
          />
          <TextField
            key={`e-${signer.email}`}
            name="signerEmail"
            label="E-Mail-Adresse"
            type="email"
            defaultValue={signer.email}
            required
          />
        </div>
      )}
    </CreateDialog>
  )
}
