import { ShieldAlertIcon, ShieldCheckIcon } from "lucide-react"
import type { Metadata } from "next"

import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { TextField } from "@/components/field"
import { PageHeader } from "@/components/page-header"
import { operatorInspectGrant } from "@/components/settings/saas-actions"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { authApi, type OperatorTenantSummary } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Betreiberkonsole" }

export default async function Page() {
  const result = await optionalFeature(
    authApi<{ items: OperatorTenantSummary[] }>("/v1/operator/tenants")
  )

  if (!result) {
    return (
      <>
        <PageHeader
          icon={ShieldAlertIcon}
          title="Betreiberkonsole"
          description="Zugriff nur für autorisierte Plattform-Betreiber."
        />
        <SettingsCard>
          <SettingsRow
            label="Keine Betreiberberechtigung"
            description="Dein Konto verfügt nicht über Betreiberrechte. Mandanten-Supportzugriffe sind ausschließlich über zeitlich begrenzte, vom Mandanten freigegebene Grants möglich."
          >
            <Badge variant="outline">Gesperrt</Badge>
          </SettingsRow>
        </SettingsCard>
      </>
    )
  }

  return (
    <>
      <PageHeader
        icon={ShieldCheckIcon}
        title="Betreiberkonsole"
        info="Mandantenübersicht (ohne personenbezogene Kundendaten) und protokollierter Supportzugriff über aktive Mandanten-Freigaben."
      />
      <SettingsSection
        title={`Mandanten (${result.items.length})`}
        description="Ein Diagnosezugriff ist technisch nur möglich, solange der Mandant unter Einstellungen → Tarif & Abo einen zeitlich begrenzten Supportzugriff erteilt hat. Jeder Abruf wird im Audit-Protokoll des Mandanten festgehalten."
      >
        <DataTable
          columns={[
            "Mandant",
            "Tarif",
            "Status",
            "Kunden / Team",
            "Support-Freigabe",
            "Erstellt",
            "",
          ]}
          empty="Keine Mandanten vorhanden."
          rows={result.items.map((tenant) => [
            <div key="n" className="flex flex-col">
              <span className="font-medium">{tenant.name}</span>
              <span className="font-mono text-xs text-muted-foreground">
                {tenant.slug}.manduo.app
              </span>
            </div>,
            <span key="p" className="capitalize">
              {tenant.planCode} ({tenant.billingCycle})
            </span>,
            <Badge
              key="s"
              variant={
                tenant.status === "active"
                  ? "success"
                  : tenant.status === "trialing"
                    ? "secondary"
                    : "warning"
              }
            >
              {tenant.status}
              {tenant.cancelAtPeriodEnd ? " · gekündigt" : ""}
            </Badge>,
            `${tenant.customerCount} / ${tenant.memberCount}`,
            tenant.activeGrantId && tenant.activeGrantExpiresAt ? (
              <div key="g" className="flex flex-col gap-0.5 text-xs">
                <Badge variant="warning">
                  Freigegeben ({tenant.activeGrantScope})
                </Badge>
                <span className="text-muted-foreground">
                  bis {formatDateTime(tenant.activeGrantExpiresAt)}
                </span>
              </div>
            ) : (
              <Badge key="g" variant="outline">
                Keine Freigabe
              </Badge>
            ),
            formatDate(tenant.createdAt),
            tenant.activeGrantId ? (
              <CreateDialog
                key="a"
                compact
                trigger="Diagnose abrufen"
                title={`Protokollierter Supportzugriff: ${tenant.name}`}
                description="Dieser Zugriff wird sofort im Support-Protokoll und in der Audit-Hashkette des Mandanten gespeichert."
                action={operatorInspectGrant.bind(null, tenant.activeGrantId)}
                submit="Protokolliert abrufen"
                outline
              >
                <TextField
                  name="note"
                  label="Ticket-Nummer / Begründung"
                  placeholder="z. B. Supportfall #1042 – Outbox-Prüfung"
                  maxLength={300}
                  required
                />
              </CreateDialog>
            ) : null,
          ])}
        />
      </SettingsSection>
    </>
  )
}
