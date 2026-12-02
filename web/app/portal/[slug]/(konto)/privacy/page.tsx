import { DownloadIcon, ShieldCheckIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"

import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { TextField } from "@/components/field"
import { PageHeader } from "@/components/page-header"
import { requestPortalGDPRErasure } from "@/components/settings/gdpr-actions"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { api, type GDPRRequest, type RetentionAssessment } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Datenschutz" }

const statusLabels: Record<GDPRRequest["status"], string> = {
  pending: "In Prüfung",
  completed: "Abgeschlossen",
  restricted: "Eingeschränkt (Art. 18)",
  rejected: "Abgelehnt",
}

export default async function Page() {
  const [me, retention, requests] = await Promise.all([
    getPortalMe(),
    api<RetentionAssessment>("/v1/portal/privacy/retention"),
    api<{ items: GDPRRequest[] }>("/v1/portal/privacy/requests"),
  ])
  const canRequest = me?.contact.role === "admin"

  return (
    <>
      <PageHeader
        icon={ShieldCheckIcon}
        title="Datenschutz &amp; DSGVO"
        description="Datenexport nach Art. 15/20 DSGVO, Aufbewahrungsfristen nach GoBD sowie Anträge auf Löschung nach Art. 17 DSGVO."
      >
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/legal-texts" />}
        >
          Rechtstexte
        </Button>
      </PageHeader>

      <SettingsSection
        title="Datenexport (Art. 15 &amp; Art. 20 DSGVO)"
        description="Lade alle zu deinem Kundenkonto gespeicherten Daten in einem maschinenlesbaren ZIP-Archiv herunter."
      >
        <SettingsCard>
          <SettingsRow
            label="Maschinenlesbarer Datenexport"
            description={
              canRequest
                ? "Enthält Stamm- und Kontaktdaten, Angebote, Aufträge, Rechnungen, öffentliche Tickets, Dokumente und Briefe."
                : "Der vollständige Konto-Export steht Konten mit Admin-Berechtigung zur Verfügung."
            }
          >
            {canRequest ? (
              <Button
                variant="outline"
                nativeButton={false}
                render={<a href="/privacy/export" />}
              >
                <DownloadIcon aria-hidden className="size-4" />
                Datenexport (ZIP) herunterladen
              </Button>
            ) : (
              <Badge variant="outline">Nur Kunden-Admin</Badge>
            )}
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Gesetzliche Aufbewahrungsfristen &amp; Löschantrag (Art. 17 / Art. 18 DSGVO)"
        description="Steuer- und handelsrechtliche Aufbewahrungspflichten (§ 147 AO, § 257 HGB) gehen einer sofortigen Löschung vor."
        action={
          canRequest ? (
            <CreateDialog
              compact
              trigger="Löschung beantragen"
              title="Löschung nach Art. 17 DSGVO beantragen"
              description="Dein Antrag wird protokolliert und vom Mandanten geprüft. Sofern gesetzliche Aufbewahrungsfristen bestehen, werden Portalzugänge gesperrt und die Verarbeitung nach Art. 18 DSGVO eingeschränkt."
              action={requestPortalGDPRErasure}
              submit="Antrag absenden"
              submitVariant="destructive"
            >
              <TextField
                name="reason"
                label="Anliegen / Hinweis (optional)"
                placeholder="z. B. Geschäftsbeziehung beendet, bitte alle Daten löschen"
                maxLength={500}
              />
            </CreateDialog>
          ) : undefined
        }
      >
        <SettingsCard>
          <SettingsRow
            label="Prüfergebnis Aufbewahrungsfristen"
            description={
              retention.canEraseCompletely
                ? "Aktuell liegen keine gesetzlichen Aufbewahrungsfristen vor."
                : `Es bestehen aktive Aufbewahrungspflichten. Eine vollständige Löschung ist frühestens ab ${retention.earliestErasureDate ? formatDate(retention.earliestErasureDate) : "Fristablauf"} möglich.`
            }
          >
            <Badge
              variant={retention.canEraseCompletely ? "success" : "secondary"}
            >
              {retention.canEraseCompletely
                ? "Keine Frist aktiv"
                : "GoBD aktiv"}
            </Badge>
          </SettingsRow>
          {retention.reasons.map((reason) => (
            <SettingsRow
              key={reason.category}
              label={reason.summary}
              description={reason.legalBasis}
            >
              <Badge variant="outline">
                bis {formatDate(reason.retentionUntil)}
              </Badge>
            </SettingsRow>
          ))}
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Eigene DSGVO-Vorgänge"
        description="Übersicht über bisherige Datenexporte und Löschanträge."
      >
        <DataTable
          columns={["Art", "Status", "Hinweis", "Datum"]}
          empty="Noch keine Vorgänge vorhanden."
          rows={requests.items.map((item) => [
            item.kind === "export" ? "Datenexport" : "Löschantrag",
            <Badge key="s" variant="outline">
              {statusLabels[item.status]}
            </Badge>,
            item.resolutionNote || item.reason || "–",
            formatDateTime(item.createdAt),
          ])}
        />
      </SettingsSection>
    </>
  )
}
