import { SettingsIcon } from "lucide-react"
import type { Metadata } from "next"

import { roles } from "@/components/contacts/roles"
import { CustomerDetails } from "@/components/customers/customer-details"
import { PageHeader } from "@/components/page-header"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Einstellungen" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null
  const { contact, customer } = me
  return (
    <>
      <PageHeader icon={SettingsIcon} title="Einstellungen" />
      <SettingsSection title="Mein Zugang">
        <SettingsCard>
          <SettingsRow label="Name">
            <span className="text-sm">
              {contact.firstName} {contact.lastName}
            </span>
          </SettingsRow>
          <SettingsRow label="E-Mail">
            <span className="text-sm">{contact.email || "–"}</span>
          </SettingsRow>
          {customer.kind === "organization" && (
            <SettingsRow label="Rolle">
              <span className="text-sm">{roles[contact.role]}</span>
            </SettingsRow>
          )}
        </SettingsCard>
      </SettingsSection>
      <SettingsSection
        title={
          customer.kind === "organization"
            ? customer.displayName
            : "Deine Daten"
        }
        description={`Änderungen teilst du bitte ${me.tenant} mit.`}
      >
        <CustomerDetails customer={customer} />
      </SettingsSection>
    </>
  )
}
