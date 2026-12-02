import { DownloadIcon, ShieldAlertIcon, ShieldCheckIcon } from "lucide-react"

import { executeCustomerGDPRErasure } from "@/components/settings/gdpr-actions"
import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { RetentionAssessment } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"

export function CustomerGDPRSection({
  customerId,
  assessment,
}: {
  customerId: string
  assessment: RetentionAssessment
}) {
  return (
    <div className="flex flex-col gap-6">
      <SettingsSection
        title="Datenexport (Art. 15 &amp; Art. 20 DSGVO)"
        description="Erzeugt ein maschinenlesbares ZIP-Archiv (JSON + Prüfsumme + Aufbewahrungsübersicht) aller gespeicherten Kundendaten ohne interne Mitarbeiternotizen."
      >
        <SettingsCard>
          <SettingsRow
            label="Vollständiger Betroffenenexport"
            description="Enthält Stammdaten, Adressen, Kontakte, Angebote, Aufträge, Rechnungen, öffentliche Tickets, freigegebene Dokumente und Briefe."
          >
            <Button
              variant="outline"
              nativeButton={false}
              render={
                <a href={`/customers/${encodeURIComponent(customerId)}/gdpr-export`} />
              }
            >
              <DownloadIcon aria-hidden className="size-4" />
              DSGVO-Export (ZIP)
            </Button>
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="Löschung &amp; GoBD-Aufbewahrungsprüfung (Art. 17 / Art. 18 DSGVO)"
        description="Gesetzliche Aufbewahrungspflichten nach § 147 AO und § 257 HGB gehen einer automatischen Löschung vor."
        action={
          !assessment.erasedAt ? (
            <CreateDialog
              compact
              trigger={
                assessment.canEraseCompletely
                  ? "DSGVO-Anonymisierung ausführen"
                  : "Verarbeitung einschränken (Art. 18)"
              }
              title={
                assessment.canEraseCompletely
                  ? "Kundendaten nach Art. 17 DSGVO anonymisieren"
                  : "Verarbeitung nach Art. 18 DSGVO einschränken"
              }
              description={
                assessment.canEraseCompletely
                  ? "Es bestehen keine aktiven GoBD-Aufbewahrungsfristen. Personenbezogene Daten werden dauerhaft anonymisiert und alle Portalzugänge gesperrt."
                  : `Aufgrund aktiver Aufbewahrungsfristen bleiben steuerrechtliche Belege unverändert erhalten. Portalzugänge werden sofort gesperrt und nicht aufbewahrungspflichtige Daten entfernt (vollständige Löschung frühestens ab ${assessment.earliestErasureDate ? formatDate(assessment.earliestErasureDate) : "Fristablauf"}).`
              }
              action={executeCustomerGDPRErasure.bind(null, customerId)}
              submit={
                assessment.canEraseCompletely
                  ? "Jetzt anonymisieren"
                  : "Einschränkung anwenden"
              }
              submitVariant="destructive"
            >
              <TextField
                name="reason"
                label="Anlass / Antrag"
                placeholder="z. B. Löschantrag per E-Mail vom 26.11.2026"
                maxLength={500}
              />
              <TextField
                name="resolutionNote"
                label="Dokumentationshinweis (optional)"
                placeholder="Wird im DSGVO-Protokoll gespeichert"
                maxLength={500}
              />
            </CreateDialog>
          ) : undefined
        }
      >
        <SettingsCard>
          <SettingsRow
            label="Aktueller Datenschutzstatus"
            description={
              assessment.erasedAt
                ? `Vollständig anonymisiert am ${formatDateTime(assessment.erasedAt)}.`
                : assessment.restrictedAt
                  ? `Verarbeitung eingeschränkt seit ${formatDateTime(assessment.restrictedAt)}.`
                  : assessment.canEraseCompletely
                    ? "Keine aktive gesetzliche Aufbewahrungsfrist – vollständige Anonymisierung ist möglich."
                    : `Aufbewahrungspflicht aktiv – vollständige Löschung frühestens ab ${assessment.earliestErasureDate ? formatDate(assessment.earliestErasureDate) : "Fristablauf"}.`
            }
          >
            {assessment.erasedAt ? (
              <Badge variant="outline">Anonymisiert (Art. 17)</Badge>
            ) : assessment.restrictedAt ? (
              <Badge variant="warning">Eingeschränkt (Art. 18)</Badge>
            ) : assessment.canEraseCompletely ? (
              <Badge variant="success">
                <ShieldCheckIcon aria-hidden className="size-3.5" />
                Löschbar
              </Badge>
            ) : (
              <Badge variant="secondary">
                <ShieldAlertIcon aria-hidden className="size-3.5" />
                GoBD-Aufbewahrung aktiv
              </Badge>
            )}
          </SettingsRow>
          {assessment.reasons.map((reason) => (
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
    </div>
  )
}
