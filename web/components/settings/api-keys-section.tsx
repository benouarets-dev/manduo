import { ArchiveIcon, KeyRoundIcon } from "lucide-react"

import {
  createAPIKey,
  revokeAPIKey,
  type APIKeyItem,
  type AuditVerification,
} from "./actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { CheckboxField, DateField, TextField } from "@/components/field"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { formatDateTime } from "@/lib/dates"

const scopeLabels: Record<string, string> = {
  read: "Lesen",
  "billing:read": "Abrechnung lesen",
  write: "Schreiben",
  admin: "Verwalten",
  mcp: "MCP-Zugang",
}

export function APIKeysSection({
  keys,
  audit,
}: {
  keys: APIKeyItem[]
  audit: AuditVerification | null
}) {
  return (
    <div className="flex flex-col gap-6">
      <SettingsSection
        title="API-Schlüssel"
        description="Schlüssel für Automatisierungen (z. B. n8n). Der geheime Wert wird nur einmal angezeigt."
        action={
          <CreateDialog
            compact
            trigger="API-Schlüssel erstellen"
            title="Neuer API-Schlüssel"
            action={createAPIKey}
            submit="Erstellen"
          >
            <TextField
              name="name"
              label="Bezeichnung"
              placeholder="z. B. n8n Workflow"
              maxLength={100}
              required
            />
            <div className="flex flex-col gap-2">
              <span className="text-sm font-medium">Berechtigungen</span>
              <CheckboxField
                name="scope_read"
                label="Lesen (GET)"
                defaultChecked
              />
              <CheckboxField
                name="scope_billing:read"
                label="Abrechnung lesen (GET)"
              />
              <CheckboxField
                name="scope_write"
                label="Schreiben (Kunden, Projekte, Vertrieb, Tickets)"
              />
              <CheckboxField
                name="scope_admin"
                label="Verwalten (Admin-Endpunkte)"
              />
              <CheckboxField name="scope_mcp" label="MCP-Zugang" />
            </div>
          </CreateDialog>
        }
      >
        <DataTable
          columns={[
            "Name",
            "Präfix",
            "Rechte",
            "Zuletzt genutzt",
            "Status",
            "",
          ]}
          empty="Noch keine API-Schlüssel erstellt."
          rows={keys.map((key) => [
            <span
              key="n"
              className="inline-flex items-center gap-2 font-medium"
            >
              <KeyRoundIcon
                aria-hidden
                className="size-4 text-muted-foreground"
              />
              {key.name}
            </span>,
            <code key="p" className="font-mono text-xs text-muted-foreground">
              {key.prefix}…
            </code>,
            <span key="s" className="flex flex-wrap gap-1">
              {key.scopes.map((scope) => (
                <Badge key={scope} variant="secondary">
                  {scopeLabels[scope] ?? scope}
                </Badge>
              ))}
            </span>,
            key.lastUsedAt ? formatDateTime(key.lastUsedAt) : "Noch nie",
            key.revokedAt ? (
              <Badge key="st" variant="outline">
                Widerrufen
              </Badge>
            ) : (
              <Badge key="st" variant="success">
                Aktiv
              </Badge>
            ),
            !key.revokedAt ? (
              <div key="a" className="flex justify-end">
                <ActionForm
                  action={revokeAPIKey.bind(null, key.id)}
                  submit="Widerrufen"
                  variant="destructive"
                  size="sm"
                  confirm="Der API-Schlüssel verliert sofort seinen Zugang."
                />
              </div>
            ) : null,
          ])}
        />
      </SettingsSection>
      {audit && (
        <SettingsSection
          title="Audit-Protokoll"
          description="Kryptografisch verkettetes Änderungsprotokoll (SHA-256)."
        >
          <SettingsCard>
            <SettingsRow
              label={
                audit.valid
                  ? `Integrität bestätigt (${audit.count} Einträge)`
                  : "Kettenprüfung fehlgeschlagen"
              }
              subtitle={
                audit.headHash
                  ? `Aktueller Hash: ${audit.headHash.slice(0, 24)}…`
                  : "Noch keine Einträge vorhanden."
              }
            >
              <Badge variant={audit.valid ? "success" : "destructive"}>
                {audit.valid ? "Intakt" : "Fehler"}
              </Badge>
            </SettingsRow>
          </SettingsCard>
        </SettingsSection>
      )}
      <SettingsSection
        title="GoBD-Prüferexport"
        description="GDPdU/GoBD-Archiv (ZIP) mit index.xml, CSV-Tabellen, ZUGFeRD-/XRechnung-Belegen, Audit-Hashkette und Prüf-Manifest."
      >
        <form
          method="GET"
          action="/settings/gobd-export"
          className="flex flex-wrap items-end gap-4 rounded-xl border bg-card p-6"
        >
          <DateField name="from" label="Von (optional)" />
          <DateField name="to" label="Bis (optional)" />
          <Button type="submit" variant="outline">
            <ArchiveIcon aria-hidden className="size-4" />
            Prüferexport (ZIP) herunterladen
          </Button>
        </form>
      </SettingsSection>
    </div>
  )
}
