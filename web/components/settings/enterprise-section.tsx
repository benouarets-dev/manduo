import { DownloadIcon, KeyRoundIcon, ShieldIcon, UsersIcon } from "lucide-react"

import {
  createCustomRole,
  createSSOGroupMapping,
  deleteCustomRole,
  deleteSSOGroupMapping,
  rotateSCIMToken,
  updateEnterpriseSSO,
} from "./enterprise-actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import {
  CheckboxField,
  SelectField,
  DateField,
  TextField,
} from "@/components/field"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  CustomRole,
  EnterpriseSSOConfig,
  SSOGroupMapping,
} from "@/lib/api"

const PERMISSION_LABELS: { key: string; label: string }[] = [
  { key: "customers:read", label: "Kunden lesen" },
  { key: "customers:write", label: "Kunden bearbeiten" },
  { key: "sales:read", label: "Vertrieb lesen" },
  { key: "sales:write", label: "Vertrieb bearbeiten" },
  { key: "billing:read", label: "Abrechnung lesen" },
  { key: "billing:write", label: "Abrechnung schreiben" },
  { key: "projects:read", label: "Projekte & Zeiten lesen" },
  { key: "projects:write", label: "Projekte & Zeiten bearbeiten" },
  { key: "documents:read", label: "Dokumente & Briefe lesen" },
  { key: "documents:write", label: "Dokumente, Briefe & Signaturen" },
  { key: "tickets:read", label: "Tickets & Chat lesen" },
  { key: "tickets:write", label: "Tickets & Chat bearbeiten" },
  { key: "audit:export", label: "Audit-Log exportieren" },
  { key: "settings:manage", label: "Einstellungen verwalten" },
]

const ROLE_LABELS: Record<string, string> = {
  admin: "Admin",
  accounting: "Buchhaltung",
  sales: "Vertrieb",
  support: "Support",
  readonly: "Nur Lesen",
}

export function EnterpriseSection({
  roles,
  sso,
  mappings,
}: {
  roles: CustomRole[]
  sso: EnterpriseSSOConfig
  mappings: SSOGroupMapping[]
}) {
  return (
    <div className="flex flex-col gap-6">
      <SettingsSection
        title="Individuelle Rollen"
        description="Definiere feingranulare Rollen je Mandant auf Basis einer Standardrolle."
        action={
          <CreateDialog
            compact
            trigger="Rolle anlegen"
            title="Neue individuelle Rolle"
            action={createCustomRole}
            submit="Rolle speichern"
          >
            <TextField
              name="name"
              label="Rollenname"
              placeholder="z. B. Projektleitung Bau"
              maxLength={80}
              required
            />
            <TextField
              name="description"
              label="Beschreibung (optional)"
              placeholder="Wofür wird diese Rolle verwendet?"
              maxLength={300}
            />
            <SelectField
              name="baseRole"
              label="Basisrolle"
              defaultValue="sales"
            >
              <option value="admin">Admin</option>
              <option value="accounting">Buchhaltung</option>
              <option value="sales">Vertrieb</option>
              <option value="support">Support</option>
              <option value="readonly">Nur Lesen</option>
            </SelectField>
            <div className="flex flex-col gap-2">
              <span className="text-sm font-medium">Berechtigungen</span>
              <div className="grid gap-2 md:grid-cols-2">
                {PERMISSION_LABELS.map((perm) => (
                  <CheckboxField
                    key={perm.key}
                    name={`perm_${perm.key}`}
                    label={perm.label}
                  />
                ))}
              </div>
            </div>
          </CreateDialog>
        }
      >
        <DataTable
          columns={["Rolle", "Basisrolle", "Berechtigungen", ""]}
          empty="Noch keine individuellen Rollen angelegt."
          rows={roles.map((role) => [
            <div key="n" className="flex flex-col">
              <span className="font-medium">{role.name}</span>
              {role.description && (
                <span className="text-xs text-muted-foreground">
                  {role.description}
                </span>
              )}
            </div>,
            <Badge key="b" variant="outline">
              {ROLE_LABELS[role.baseRole] ?? role.baseRole}
            </Badge>,
            <div key="p" className="flex flex-wrap gap-1">
              {role.permissions.length > 0 ? (
                role.permissions.map((p) => (
                  <Badge key={p} variant="secondary">
                    {p}
                  </Badge>
                ))
              ) : (
                <span className="text-xs text-muted-foreground">
                  Basisrechte
                </span>
              )}
            </div>,
            <ActionForm
              key="d"
              action={deleteCustomRole.bind(null, role.id)}
              submit="Löschen"
              variant="destructive"
              size="sm"
              confirm="Die individuelle Rolle wird entfernt. Betroffene Gruppen-Mappings fallen auf die Basisrolle zurück."
            />,
          ])}
        />
      </SettingsSection>

      <SettingsSection
        title="Mandanten-SSO (SAML / OIDC) &amp; SCIM"
        description="Identitätskonfiguration für eigenen Unternehmens-IdP über opngw (M17/M20). Client-Secrets werden mit AEAD verschlüsselt gespeichert."
      >
        <div className="rounded-xl border bg-card p-6">
          <ActionForm
            action={updateEnterpriseSSO}
            submit="SSO-Konfiguration speichern"
          >
            <div className="grid gap-4 md:grid-cols-2">
              <SelectField
                name="protocol"
                label="SSO-Protokoll"
                defaultValue={sso.protocol}
              >
                <option value="none">Deaktiviert (Standard-Login)</option>
                <option value="oidc">OpenID Connect (OIDC)</option>
                <option value="saml">SAML 2.0</option>
              </SelectField>
              <TextField
                name="idpName"
                label="Identity Provider Name"
                defaultValue={sso.idpName}
                placeholder="z. B. Microsoft Entra ID, Okta, Keycloak"
              />
              <TextField
                name="issuerUrl"
                label="OIDC Issuer-URL (HTTPS)"
                defaultValue={sso.issuerUrl}
                placeholder="https://login.microsoftonline.com/.../v2.0"
              />
              <TextField
                name="metadataUrl"
                label="SAML Metadaten-URL (HTTPS)"
                defaultValue={sso.metadataUrl}
                placeholder="https://idp.beispiel.de/metadata.xml"
              />
              <TextField
                name="clientId"
                label="Client-ID (OIDC)"
                defaultValue={sso.clientId}
              />
              <TextField
                name="clientSecret"
                label="Client-Secret (leer lassen zum Beibehalten)"
                type="password"
                placeholder={
                  sso.hasClientSecret
                    ? "•••••••• (gespeichert)"
                    : "Neues Secret"
                }
              />
              <TextField
                name="allowedDomains"
                label="Erlaubte E-Mail-Domains (kommagetrennt)"
                defaultValue={sso.allowedDomains.join(", ")}
                placeholder="firma.de, tochter.de"
              />
            </div>
            <div className="flex flex-col gap-2 pt-2">
              <CheckboxField
                name="enforced"
                label="SSO-Pflicht aktivieren (Anmeldung nur über konfigurierten IdP)"
                defaultChecked={sso.enforced}
              />
              <CheckboxField
                name="scimEnabled"
                label="SCIM-Bereitstellung aktivieren (automatische Nutzer- & Gruppensynchronisation)"
                defaultChecked={sso.scimEnabled}
              />
            </div>
          </ActionForm>
        </div>

        <SettingsCard>
          <SettingsRow
            label="SCIM-Bearer-Token"
            description={
              sso.scimTokenPrefix
                ? `Aktives Token-Präfix: ${sso.scimTokenPrefix}… (nur als SHA-256-Hash gespeichert).`
                : "Noch kein SCIM-Token generiert."
            }
          >
            <ActionForm
              action={rotateSCIMToken}
              submit={
                <>
                  <KeyRoundIcon aria-hidden className="size-4" />
                  {sso.scimTokenPrefix
                    ? "Token rotieren"
                    : "SCIM-Token erstellen"}
                </>
              }
              variant="outline"
              size="sm"
            />
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="IdP-/SCIM-Gruppen-Mapping"
        description="Ordnet Gruppen aus Entra ID, Okta oder opngw automatisch Manduo-Rollen zu."
        action={
          <CreateDialog
            compact
            trigger="Mapping hinzufügen"
            title="Neues Gruppen-Mapping"
            action={createSSOGroupMapping}
            submit="Speichern"
          >
            <TextField
              name="idpGroup"
              label="IdP-Gruppenname"
              placeholder="z. B. Entra-Buchhaltung"
              maxLength={120}
              required
            />
            <SelectField
              name="targetRole"
              label="Ziel-Basisrolle"
              defaultValue="readonly"
            >
              <option value="admin">Admin</option>
              <option value="accounting">Buchhaltung</option>
              <option value="sales">Vertrieb</option>
              <option value="support">Support</option>
              <option value="readonly">Nur Lesen</option>
            </SelectField>
            {roles.length > 0 && (
              <SelectField
                name="customRoleId"
                label="Individuelle Rolle (optional)"
                defaultValue=""
              >
                <option value="">Keine individuelle Rolle</option>
                {roles.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
              </SelectField>
            )}
          </CreateDialog>
        }
      >
        <DataTable
          columns={["IdP-Gruppe", "Basisrolle", "Individuelle Rolle", ""]}
          empty="Noch keine Gruppen-Mappings konfiguriert."
          rows={mappings.map((m) => [
            <span
              key="g"
              className="inline-flex items-center gap-1.5 font-medium"
            >
              <UsersIcon aria-hidden className="size-4 text-muted-foreground" />
              {m.idpGroup}
            </span>,
            <Badge key="r" variant="outline">
              {ROLE_LABELS[m.targetRole] ?? m.targetRole}
            </Badge>,
            m.customRoleName ? (
              <Badge key="c" variant="secondary">
                <ShieldIcon aria-hidden className="size-3.5" />
                {m.customRoleName}
              </Badge>
            ) : (
              "–"
            ),
            <ActionForm
              key="d"
              action={deleteSSOGroupMapping.bind(null, m.id)}
              submit="Entfernen"
              variant="destructive"
              size="sm"
            />,
          ])}
        />
      </SettingsSection>

      <SettingsSection
        title="Revisionssicherer Audit-Export (CSV / JSON)"
        description="Exportiert alle protokollierten Vorgänge inklusive SHA-256-Hashketten-Nachweis für Compliance- und Sicherheitsprüfungen."
      >
        <form
          method="GET"
          action="/settings/audit-export"
          className="flex flex-wrap items-end gap-4 rounded-xl border bg-card p-6"
        >
          <SelectField name="format" label="Format" defaultValue="json">
            <option value="json">JSON (inkl. Hashketten-Verifikation)</option>
            <option value="csv">CSV (UTF-8-BOM, Semikolon)</option>
          </SelectField>
          <DateField name="from" label="Von (optional)" />
          <DateField name="to" label="Bis (optional)" />
          <TextField
            name="action"
            label="Aktions-Präfix (optional)"
            placeholder="z. B. invoice. oder gdpr."
          />
          <Button type="submit" variant="outline">
            <DownloadIcon aria-hidden className="size-4" />
            Audit-Log exportieren
          </Button>
        </form>
      </SettingsSection>
    </div>
  )
}
