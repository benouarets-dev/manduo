import { LayoutDashboardIcon } from "lucide-react"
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

import { PortalWork } from "./portal-work"

export const metadata: Metadata = { title: "Meine Vorgänge" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null
  const { contact, customer } = me
  const organization = customer.kind === "organization"
  return (
    <>
      <PageHeader
        icon={LayoutDashboardIcon}
        title="Meine Vorgänge"
        description={`Dein Portal bei ${me.tenant}.`}
      />
      <PortalWork me={me} />
      {organization && (
        <SettingsSection title="Dein Zugang">
          <SettingsCard>
            <SettingsRow label="E-Mail">
              <span className="text-sm text-muted-foreground">
                {contact.email || "–"}
              </span>
            </SettingsRow>
            <SettingsRow label="Rolle">
              <span className="text-sm text-muted-foreground">
                {roles[contact.role]}
              </span>
            </SettingsRow>
          </SettingsCard>
        </SettingsSection>
      )}
      <SettingsSection
        title={organization ? customer.displayName : "Deine Daten"}
        description={`Änderungen teilst du bitte ${me.tenant} mit.`}
      >
        <CustomerDetails customer={customer} />
      </SettingsSection>
    </>
  )
}
