import { PencilIcon, Trash2Icon } from "lucide-react"

import {
  createTextTemplate,
  deleteTextTemplate,
  updateTextTemplate,
} from "./company-branding-actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { SelectField, TextAreaField, TextField } from "@/components/field"
import { InfoHint } from "@/components/info-hint"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Checkbox } from "@/components/ui/checkbox"
import type { TextTemplate } from "@/lib/api"

const templateTypeLabels: Record<string, string> = {
  email_all: "E-Mail (Alle Dokumente) Nachricht",
  quote_header: "Angebot Kopf-Text",
  quote_footer: "Angebot Fuß-Text",
  email_quote: "E-Mail (Angebot) Nachricht",
  invoice_header: "Rechnung Kopf-Text",
  invoice_footer: "Rechnung Fuß-Text",
  email_invoice: "E-Mail (Rechnung) Nachricht",
  email_invoice_signature: "E-Mail (Rechnung) Signatur",
  email_payment_confirmation: "E-Mail (Zahlungsbestätigung) Nachricht",
  reminder_header: "Mahnung Kopf-Text",
  reminder_footer: "Mahnung Fuß-Text",
  delivery_note_header: "Lieferschein Kopf-Text",
  delivery_note_footer: "Lieferschein Fuß-Text",
  letter_body: "Geschäftsbrief Vorlage",
}

const templateTypeOptions = Object.entries(templateTypeLabels)

const placeholderHint =
  "Platzhalter: [%ANREDE%], [%KUNDENNAME%], [%DOKUMENTNUMMER%], [%BETRAG%], [%ZAHLUNGSZIEL%], [%ZAHLDATUM%], [%KONTAKTPERSON%]"

function TemplateFormFields({ template }: { template?: TextTemplate }) {
  return (
    <>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <TextField
          name="name"
          label="Name"
          defaultValue={template?.name ?? ""}
          placeholder="z. B. Standard oder SEPA Lastschrift"
          maxLength={120}
          required
        />
        <SelectField
          name="docType"
          label="Typ"
          defaultValue={template?.docType ?? "invoice_header"}
        >
          {templateTypeOptions.map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </SelectField>
      </div>
      <TextAreaField
        name="body"
        label="Text"
        hint={placeholderHint}
        defaultValue={template?.body ?? ""}
        placeholder="Sehr geehrte Damen und Herren, …"
        rows={6}
        required
      />
      <label className="flex items-center gap-2 text-sm">
        <Checkbox
          name="isDefault"
          defaultChecked={template?.isDefault ?? false}
        />
        <span>Als Standardvorlage für diesen Typ verwenden</span>
      </label>
    </>
  )
}

export function TextTemplatesSection({
  templates,
}: {
  templates: TextTemplate[]
}) {
  return (
    <SettingsSection
      title="Textvorlagen"
      description="Wiederverwendbare Kopf-, Fuß-, E-Mail- und Briefvorlagen für Angebote, Rechnungen, Mahnungen, Lieferscheine und Geschäftsbriefe."
      action={
        <div className="flex items-center gap-2">
          <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
            Platzhalter
            <InfoHint
              title="Verfügbare Platzhalter"
              content={placeholderHint}
            />
          </span>
          <CreateDialog
            trigger="Textvorlage erstellen"
            title="Textvorlage erstellen"
            action={createTextTemplate}
            submit="Speichern"
          >
            <TemplateFormFields />
          </CreateDialog>
        </div>
      }
    >
      <div className="flex w-full flex-col gap-3">
        <DataTable
          columns={["Name", "Typ", "Text-Vorschau", "Standard", ""]}
          empty="Noch keine Textvorlagen angelegt."
          rows={templates.map((tpl) => [
            <span key="n" className="font-medium">
              {tpl.name}
            </span>,
            <span key="t" className="whitespace-nowrap">
              {templateTypeLabels[tpl.docType] ?? tpl.docType}
            </span>,
            <span
              key="p"
              className="block max-w-md truncate text-sm text-muted-foreground"
              title={tpl.body}
            >
              {tpl.body.replace(/\s+/g, " ")}
            </span>,
            tpl.isDefault ? (
              <Badge key="s" variant="secondary">
                Standard
              </Badge>
            ) : (
              <span key="s" className="text-xs text-muted-foreground">
                –
              </span>
            ),
            <div key="a" className="flex justify-end gap-1">
              <CreateDialog
                icon={<PencilIcon />}
                trigger="Bearbeiten"
                title={`Textvorlage „${tpl.name}“ bearbeiten`}
                action={updateTextTemplate.bind(null, tpl.id)}
                submit="Speichern"
              >
                <TemplateFormFields template={tpl} />
              </CreateDialog>
              <ActionForm
                action={deleteTextTemplate.bind(null, tpl.id)}
                submit="Löschen"
                icon={<Trash2Icon />}
                confirm={`Textvorlage „${tpl.name}“ wirklich löschen?`}
              />
            </div>,
          ])}
        />
      </div>
    </SettingsSection>
  )
}
