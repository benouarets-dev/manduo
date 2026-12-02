import Link from "next/link"
import { ShieldCheckIcon } from "lucide-react"

import { processGDPRRequest } from "./gdpr-actions"
import { ActionForm } from "@/components/action-form"
import { CreateDialog } from "@/components/create-dialog"
import { DataTable } from "@/components/data-table"
import { TextField } from "@/components/field"
import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Badge } from "@/components/ui/badge"
import type { GDPRRequest } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"

const kindLabels: Record<GDPRRequest["kind"], string> = {
  export: "Datenexport (Art. 15/20)",
  erasure: "Löschung (Art. 17/18)",
}

const statusMeta: Record<
  GDPRRequest["status"],
  {
    label: string
    variant: "secondary" | "success" | "warning" | "destructive"
  }
> = {
  pending: { label: "Offen", variant: "warning" },
  completed: { label: "Abgeschlossen", variant: "success" },
  restricted: { label: "Eingeschränkt (Art. 18)", variant: "secondary" },
  rejected: { label: "Abgelehnt", variant: "destructive" },
}

export function GDPRSection({ requests }: { requests: GDPRRequest[] }) {
  const pendingCount = requests.filter((r) => r.status === "pending").length

  return (
    <div className="flex flex-col gap-6">
      <SettingsSection
        title="DSGVO &amp; GoBD-Grundsatz"
        description="Auskunfts-, Datenportabilitäts- und Löschvorgänge nach DSGVO mit automatischer GoBD-Aufbewahrungsprüfung (§ 147 AO / § 257 HGB)."
      >
        <SettingsCard>
          <SettingsRow
            label="Aufbewahrungspflicht geht automatischer Löschung vor"
            description="Bei aktiven Rechnungen (8 Jahre), Aufträgen (6 Jahre) oder Dokumenten mit Aufbewahrungsfrist (6–10 Jahre) sperrt Manduo alle Zugänge und schränkt die Verarbeitung nach Art. 18 DSGVO ein, ohne GoBD-Belege zu zerstören."
          >
            <Badge variant="secondary">
              <ShieldCheckIcon aria-hidden className="size-3.5" />
              Aktiv
            </Badge>
          </SettingsRow>
          <SettingsRow
            label="Offene Betroffenenanträge"
            description="Anträge aus dem Kundenportal erscheinen hier und können direkt geprüft und ausgeführt werden."
          >
            <Badge variant={pendingCount > 0 ? "warning" : "outline"}>
              {pendingCount} offen
            </Badge>
          </SettingsRow>
        </SettingsCard>
      </SettingsSection>

      <SettingsSection
        title="DSGVO-Protokoll (Exporte &amp; Löschanträge)"
        description="Revisionssicher dokumentierte Betroffenenanfragen aller Endkunden."
      >
        <DataTable
          columns={[
            "Kunde",
            "Art",
            "Herkunft",
            "Status",
            "Aufbewahrung bis / Hinweis",
            "Erstellt",
            "",
          ]}
          empty="Noch keine DSGVO-Vorgänge protokolliert."
          rows={requests.map((req) => {
            const meta = statusMeta[req.status]
            return [
              <Link
                key="c"
                href={`/customers/${req.customerId}?tab=privacy`}
                className="font-medium underline-offset-4 hover:underline"
              >
                {req.customerName}
              </Link>,
              <span key="k">{kindLabels[req.kind]}</span>,
              <Badge key="o" variant="outline">
                {req.requestedByRole === "portal" ? "Portal" : "Verwaltung"}
              </Badge>,
              <Badge key="s" variant={meta.variant}>
                {meta.label}
              </Badge>,
              <div key="n" className="max-w-xs text-xs text-muted-foreground">
                {req.retentionUntil && (
                  <p className="font-medium text-foreground">
                    Frühestens löschbar ab {formatDate(req.retentionUntil)}
                  </p>
                )}
                <p>{req.resolutionNote || req.reason || "–"}</p>
              </div>,
              formatDateTime(req.createdAt),
              req.status === "pending" ? (
                <div key="a" className="flex items-center justify-end gap-2">
                  <ActionForm
                    action={processGDPRRequest.bind(null, req.id, "execute")}
                    submit="Ausführen"
                    variant="destructive"
                    size="sm"
                    confirm="Manduo prüft gesetzliche GoBD-Aufbewahrungsfristen. Ohne Frist werden alle personenbezogenen Daten sofort anonymisiert; mit Frist wird die Verarbeitung nach Art. 18 DSGVO eingeschränkt und der Portalzugang gesperrt."
                  />
                  <CreateDialog
                    compact
                    trigger="Ablehnen"
                    title="Löschantrag ablehnen"
                    description="Dokumentiere die rechtliche Begründung für die Ablehnung (z. B. laufender Vertrag)."
                    action={processGDPRRequest.bind(null, req.id, "reject")}
                    submit="Ablehnung speichern"
                    outline
                  >
                    <TextField
                      name="resolutionNote"
                      label="Begründung"
                      placeholder="z. B. Laufender Wartungsvertrag bis 31.12.2027"
                      maxLength={500}
                      required
                    />
                  </CreateDialog>
                </div>
              ) : null,
            ]
          })}
        />
      </SettingsSection>
    </div>
  )
}
