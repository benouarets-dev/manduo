import {
  BanIcon,
  CircleCheckIcon,
  MailPlusIcon,
  PencilIcon,
} from "lucide-react"

import {
  createContact,
  inviteContact,
  setEnabled,
  updateContact,
} from "./actions"
import { RoleFields } from "./role-fields"
import { roles } from "./roles"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { TextField } from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import type { Contact, ContactPage } from "@/lib/api"

const statuses = {
  none: { label: "Kein Zugang", variant: "outline" },
  invited: { label: "Eingeladen", variant: "warning" },
  active: { label: "Aktiv", variant: "success" },
  disabled: { label: "Gesperrt", variant: "destructive" },
} as const

function ContactFields({
  contact,
  ownAccess,
}: {
  contact?: Contact
  ownAccess?: boolean
}) {
  const row = "flex flex-wrap gap-4"
  return (
    <>
      {!contact && <IdempotencyKey />}
      <div className={row}>
        <TextField
          name="firstName"
          label="Vorname"
          defaultValue={contact?.firstName}
          readOnly={contact?.managed}
          required
        />
        <TextField
          name="lastName"
          label="Nachname"
          defaultValue={contact?.lastName}
          readOnly={contact?.managed}
          required
        />
      </div>
      <div className={row}>
        <TextField
          name="email"
          label="E-Mail"
          type="email"
          defaultValue={contact?.email}
          readOnly={contact?.managed}
        />
        <TextField
          name="phone"
          label="Telefon"
          type="tel"
          defaultValue={contact?.phone}
          readOnly={contact?.managed}
        />
      </div>
      <RoleFields contact={contact} ownAccess={ownAccess} />
    </>
  )
}

/** Ansprechpartner und ihre Portalzugänge, in der Verwaltung und im Portal. */
export function ContactsSection({
  title,
  description,
  contacts,
  customer,
  self,
  person,
  readOnly,
}: {
  title: string
  description: string
  contacts: ContactPage
  /** `null` im Portal: dort gilt der eigene Kunde. */
  customer: string | null
  /** Der eigene Kontakt im Portal. */
  self?: string
  /** Privatkunden werden über ihre Stammdaten geändert. */
  person?: boolean
  readOnly?: boolean
}) {
  return (
    <SettingsSection
      title={title}
      description={description}
      action={
        !person &&
        !readOnly && (
          <CreateDialog
            compact
            trigger={customer ? "Neuer Kontakt" : "Neuer Mitarbeiter"}
            title={customer ? "Neuer Kontakt" : "Neuer Mitarbeiter"}
            description="Der Zugang entsteht erst mit einer Einladung."
            action={createContact.bind(null, customer)}
            submit="Anlegen"
          >
            <ContactFields />
          </CreateDialog>
        )
      }
    >
      <ListView>
        {!person && <ListToolbar list="contacts" />}
        <DataTable
          columns={["Name", "E-Mail", "Rolle", "Zugang", ""]}
          empty="Noch keine Kontakte."
          rows={contacts.items.map((contact) => {
            const status = statuses[contact.status]
            const name = `${contact.firstName} ${contact.lastName}`
            const invitable =
              contact.status === "none" || contact.status === "invited"
            return [
              <span key="n" className="font-medium">
                {name}
                {contact.id === self && (
                  <span className="text-muted-foreground"> (du)</span>
                )}
              </span>,
              contact.email || "–",
              person ? (
                "–"
              ) : (
                <span key="r" className="flex flex-wrap items-center gap-2">
                  <Badge variant="secondary">{roles[contact.role]}</Badge>
                  {contact.approver && contact.role !== "admin" && (
                    <Badge variant="default">Freigabe</Badge>
                  )}
                </span>
              ),
              <Badge key="s" variant={status.variant}>
                {status.label}
              </Badge>,
              !readOnly && (
                <div key={contact.id} className="flex justify-end gap-1">
                  {!person && (
                    <CreateDialog
                      icon={<PencilIcon />}
                      trigger="Bearbeiten"
                      title={name}
                      action={updateContact.bind(
                        null,
                        customer,
                        contact.id,
                        contact.version
                      )}
                      submit="Speichern"
                    >
                      <ContactFields
                        contact={contact}
                        ownAccess={contact.id === self}
                      />
                    </CreateDialog>
                  )}
                  {invitable && (
                    <CreateDialog
                      icon={<MailPlusIcon />}
                      trigger="Einladen"
                      title={`${name} einladen`}
                      description="Erzeugt einen Link, der sieben Tage gilt. Ein früherer Link wird ungültig."
                      action={inviteContact.bind(null, customer, contact.id)}
                      submit="Einladungslink erstellen"
                    />
                  )}
                  {contact.id !== self &&
                    (contact.status === "disabled" ? (
                      <ActionForm
                        action={setEnabled.bind(
                          null,
                          customer,
                          contact.id,
                          true
                        )}
                        submit="Freigeben"
                        icon={<CircleCheckIcon />}
                      />
                    ) : (
                      <ActionForm
                        action={setEnabled.bind(
                          null,
                          customer,
                          contact.id,
                          false
                        )}
                        submit="Sperren"
                        icon={<BanIcon />}
                        confirm={`${name} verliert den Zugang zum Portal. Offene Einladungen werden ungültig.`}
                      />
                    ))}
                </div>
              ),
            ]
          })}
        />
        <Pager total={contacts.total} />
      </ListView>
    </SettingsSection>
  )
}
