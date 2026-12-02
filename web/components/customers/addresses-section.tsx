import { MapPinIcon, Trash2Icon } from "lucide-react"

import {
  createCustomerAddress,
  deleteCustomerAddress,
  type CustomerAddress,
} from "./address-actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { SelectField, TextField } from "@/components/field"
import { SettingsSection } from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"

const addressKinds: Record<CustomerAddress["kind"], string> = {
  billing: "Rechnungsadresse",
  shipping: "Lieferadresse",
  site: "Standort / Baustelle",
  other: "Sonstige",
}

export function CustomerAddressesSection({
  customerId,
  addresses,
  readOnly,
  managed,
}: {
  customerId: string
  addresses: CustomerAddress[]
  readOnly: boolean
  managed?: boolean
}) {
  const locked = readOnly || Boolean(managed)
  return (
    <SettingsSection
      title="Weitere Adressen"
      description={
        managed
          ? "Adressen werden in sevDesk geführt und können dort bearbeitet werden."
          : "Zusätzliche Rechnungs-, Liefer- oder Standortadressen dieses Kunden."
      }
      action={
        !locked && (
          <CreateDialog
            compact
            trigger="Adresse hinzufügen"
            title="Weitere Adresse"
            action={createCustomerAddress.bind(null, customerId)}
            submit="Speichern"
          >
            <TextField
              name="label"
              label="Bezeichnung"
              placeholder="z. B. Lager Süd"
              required
            />
            <SelectField name="kind" label="Art" defaultValue="shipping">
              {Object.entries(addressKinds).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectField>
            <TextField name="street" label="Straße und Hausnummer" />
            <div className="grid gap-4 sm:grid-cols-3">
              <TextField name="postalCode" label="PLZ" />
              <TextField name="city" label="Ort" />
              <TextField
                name="country"
                label="Land"
                defaultValue="DE"
                maxLength={2}
              />
            </div>
          </CreateDialog>
        )
      }
    >
      {addresses.length === 0 ? (
        <p className="rounded-xl border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
          {managed
            ? "Keine weiteren Adressen aus sevDesk vorhanden."
            : "Noch keine weiteren Adressen hinterlegt."}
        </p>
      ) : (
        <ul className="divide-y overflow-hidden rounded-xl border bg-card">
          {addresses.map((addr) => (
            <li
              key={addr.id}
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
            >
              <div className="flex min-w-0 items-start gap-3">
                <MapPinIcon
                  aria-hidden
                  className="mt-0.5 size-4 shrink-0 text-muted-foreground"
                />
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{addr.label}</span>
                    <Badge variant="secondary">{addressKinds[addr.kind]}</Badge>
                  </div>
                  <p className="text-sm text-muted-foreground">
                    {[
                      addr.street,
                      [addr.postalCode, addr.city].filter(Boolean).join(" "),
                      addr.country,
                    ]
                      .filter(Boolean)
                      .join(", ") || "–"}
                  </p>
                </div>
              </div>
              {!locked && (
                <ActionForm
                  action={deleteCustomerAddress.bind(null, customerId, addr.id)}
                  submit="Adresse löschen"
                  icon={<Trash2Icon />}
                  confirm="Diese Adresse wird gelöscht."
                  className="flex"
                />
              )}
            </li>
          ))}
        </ul>
      )}
    </SettingsSection>
  )
}
