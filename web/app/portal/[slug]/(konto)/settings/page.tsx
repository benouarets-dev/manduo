import { SettingsIcon } from "lucide-react"
import type { Metadata } from "next"

import { PageHeader } from "@/components/page-header"
import { SettingsSection } from "@/components/settings-list"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Einstellungen" }

export default async function Page() {
  const me = await getPortalMe()
  if (!me) return null
  return (
    <>
      <PageHeader icon={SettingsIcon} title="Einstellungen" />
      <SettingsSection title="Mein Zugang">
        <div className="rounded-lg border bg-card px-4 py-3 text-sm">
          <div className="font-medium">
            {me.contact.firstName} {me.contact.lastName}
          </div>
          <div className="text-muted-foreground">{me.contact.email}</div>
        </div>
      </SettingsSection>
    </>
  )
}
