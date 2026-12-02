"use client"

import { ActionForm } from "@/components/action-form"
import { TextField } from "@/components/field"
import { SettingsCard, SettingsSection } from "@/components/settings-list"
import { updateMemberExternalRef } from "@/components/settings/company-branding-actions"
import { Badge } from "@/components/ui/badge"
import type { Member } from "@/lib/api"

const roleLabels: Record<Member["role"], string> = {
  owner: "Inhaber",
  admin: "Administrator",
  accounting: "Buchhaltung",
  sales: "Vertrieb",
  support: "Support",
  readonly: "Nur Lesen",
}

export function StaffMembersSection({ members }: { members: Member[] }) {
  return (
    <SettingsSection
      title="Mitarbeiter &amp; externe Zeichen"
      description="Jeder Mitarbeiter erhält automatisch eine fortlaufende Mitarbeiternummer (ab 1000) sowie ein eindeutiges externes Zeichen nach dem Schema Initialen + Nummer (z. B. BB-1000). Dieses Zeichen erscheint automatisch als „Unser Zeichen“ auf Rechnungen, Angeboten, Lieferscheinen, Mahnungen und Geschäftsbriefen."
    >
      <SettingsCard>
        {members.length === 0 ? (
          <div className="px-4 py-6 text-sm text-muted-foreground">
            Keine Mitarbeiter im Mandanten gefunden.
          </div>
        ) : (
          members.map((member) => (
            <div
              key={member.id}
              className="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-end sm:justify-between"
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="truncate text-sm font-medium">
                    {member.name}
                  </span>
                  <Badge variant="outline">
                    {roleLabels[member.role] ?? member.role}
                  </Badge>
                  <Badge variant="secondary" className="font-mono">
                    {member.externalRef}
                  </Badge>
                </div>
                <p className="mt-0.5 truncate text-xs text-muted-foreground">
                  {member.email} · Mitarbeiternr. {member.employeeNumber}
                </p>
              </div>

              <div className="w-full sm:w-auto sm:min-w-[380px]">
                <ActionForm
                  action={updateMemberExternalRef.bind(null, member.id)}
                  submit="Speichern"
                  size="sm"
                  className="flex flex-col gap-2 sm:flex-row sm:items-end"
                >
                  <div className="grid flex-1 grid-cols-[100px_1fr] gap-2">
                    <TextField
                      name="employeeNumber"
                      label="Nr."
                      type="number"
                      min={1}
                      defaultValue={String(member.employeeNumber)}
                      required
                    />
                    <TextField
                      name="externalRef"
                      label="Externes Zeichen"
                      defaultValue={member.externalRef}
                      placeholder="Leer = automatisch (z. B. BB-1000)"
                      maxLength={32}
                    />
                  </div>
                </ActionForm>
              </div>
            </div>
          ))
        )}
      </SettingsCard>
    </SettingsSection>
  )
}
