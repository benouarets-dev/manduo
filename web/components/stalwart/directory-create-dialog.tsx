import { CreateDialog } from "@/components/create-dialog"
import { TextAreaField, TextField } from "@/components/field"
import {
  createDirectoryMailbox,
  createStalwartDomain,
} from "@/components/stalwart/actions"
import { MailSelectField } from "@/components/stalwart/mail-select-field"

export type CustomerOption = {
  id: string
  name: string
  number?: string
}

export function DirectoryCreateDialog({
  isDomains,
  customers,
}: {
  isDomains: boolean
  customers: CustomerOption[]
}) {
  const title = isDomains ? "Domain anlegen" : "Postfach anlegen"
  const assignment = {
    value: "assignment",
    label: "Kundenzuordnung",
    content: (
      <MailSelectField
        name="customerId"
        label="Kunde"
        defaultValue=""
        options={[
          ["", "Noch keinem Kunden zuordnen"],
          ...customers.map(({ id, name, number }): [string, string] => [
            id,
            number ? `${name} (${number})` : name,
          ]),
        ]}
      />
    ),
  }

  return (
    <CreateDialog
      trigger={title}
      title={title}
      description={
        isDomains
          ? "Lege eine Domain an und ordne sie bei Bedarf einem Kunden zu."
          : "Lege eine E-Mail-Adresse mit Speicher und optionaler Kundenzuordnung an."
      }
      action={isDomains ? createStalwartDomain : createDirectoryMailbox}
      submit="Anlegen"
      sections={
        isDomains
          ? [
              {
                value: "domain",
                label: "Domain-Daten",
                content: (
                  <>
                    <TextField
                      name="name"
                      label="Domain"
                      required
                      placeholder="beispiel-kunde.de"
                    />
                    <TextField
                      name="description"
                      label="Beschreibung"
                      placeholder="z. B. Hauptdomain"
                    />
                  </>
                ),
              },
              assignment,
            ]
          : [
              {
                value: "mailbox",
                label: "Postfach-Daten",
                content: (
                  <>
                    <TextField
                      name="email"
                      label="E-Mail-Adresse"
                      type="email"
                      required
                      placeholder="info@beispiel-kunde.de"
                    />
                    <TextField name="displayName" label="Anzeigename" />
                    <TextAreaField
                      name="aliases"
                      label="Aliase"
                      hint="Mehrere Adressen mit Komma, Semikolon oder Zeilenumbruch trennen."
                    />
                  </>
                ),
              },
              {
                value: "storage",
                label: "Speicher und Zugang",
                content: (
                  <>
                    <TextField
                      name="quotaGb"
                      label="Speicher (GB)"
                      type="number"
                      min={1}
                      defaultValue="10"
                    />
                    <TextField
                      name="password"
                      label="Initial-Passwort"
                      type="password"
                      autoComplete="new-password"
                      maxLength={undefined}
                      hint="Optional. Wird für die Anlage auf Stalwart verwendet."
                    />
                  </>
                ),
              },
              assignment,
            ]
      }
    />
  )
}
