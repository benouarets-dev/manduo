import Link from "next/link"

import { AuditFilters } from "@/components/settings/audit-filters"
import { DataTable } from "@/components/data-table"
import { Button } from "@/components/ui/button"
import { api, type AuditPage } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

/** Bereiche des Protokolls: Präfix der Aktion und Bezeichnung. */
export const auditAreas: [string, string][] = [
  ["customer.", "Kunden"],
  ["contact.", "Kontakte"],
  ["invoice.", "Rechnungen"],
  ["quote.", "Angebote"],
  ["order.", "Aufträge"],
  ["expense.", "Ausgaben"],
  ["bank_transaction.", "Zahlungen"],
  ["document.", "Dokumente"],
  ["contract.", "Verträge"],
  ["ticket.", "Tickets"],
  ["project.", "Projekte"],
  ["print.", "Druckservice"],
  ["stalwart.", "E-Mail-Server"],
  ["outlook.", "Outlook"],
  ["payment_account.", "Zahlungskonten"],
  ["website.", "Websites"],
  ["api_key.", "API-Schlüssel"],
  ["role.", "Rollen"],
  ["audit.", "Protokoll"],
]

const verbs: Record<string, string> = {
  created: "angelegt",
  updated: "geändert",
  deleted: "gelöscht",
  archived: "archiviert",
  restored: "wiederhergestellt",
  sent: "versendet",
  imported: "importiert",
  exported: "exportiert",
  matched: "zugeordnet",
  cancelled: "storniert",
  approved: "freigegeben",
  declined: "abgelehnt",
  accepted: "angenommen",
  payment_recorded: "Zahlung erfasst",
  settings_updated: "Einstellungen geändert",
  terms_saved: "Laufzeit gespeichert",
  job_released: "Auftrag wieder freigegeben",
  mail_rules_saved: "Abwesenheit/Weiterleitung gespeichert",
  monitor_saved: "Überwachung geändert",
  synced: "synchronisiert",
  directory_synced: "Verzeichnis synchronisiert",
  composed: "verfasst",
  mail_connected: "Postfach verbunden",
  created_by_import: "beim Import angelegt",
  exported_audit: "exportiert",
}

/** Lesbare Bezeichnung: „invoice.payment_recorded“ wird „Rechnungen: Zahlung erfasst“. */
function label(action: string) {
  const area = auditAreas.find(([prefix]) => action.startsWith(prefix))
  const rest = action.slice(action.indexOf(".") + 1)
  const verb =
    verbs[rest] ?? verbs[rest.split(".")[0]] ?? rest.replaceAll("_", " ")
  return area ? `${area[1]}: ${verb}` : action
}

/** Protokoll aller Änderungen im Mandanten, neueste zuerst, mit Filtern in der Adresse. */
export async function AuditLogSection({
  query,
}: {
  query: Record<string, string | string[] | undefined>
}) {
  const pick = (key: string) =>
    typeof query[key] === "string" ? (query[key] as string) : ""
  const filters = {
    from: pick("from"),
    to: pick("to"),
    action: pick("action"),
    userId: pick("userId"),
  }
  const params = new URLSearchParams({ limit: "50" })
  for (const [k, v] of Object.entries(filters)) if (v) params.set(k, v)
  if (pick("before")) params.set("before", pick("before"))
  const page = await api<AuditPage>(`/v1/audit/events?${params}`)
  const older = new URLSearchParams({ tab: "audit" })
  for (const [k, v] of Object.entries(filters)) if (v) older.set(k, v)
  older.set("before", String(page.nextBefore))

  return (
    <div className="space-y-4">
      <AuditFilters values={filters} areas={auditAreas} actors={page.actors} />
      <DataTable
        columns={["Zeitpunkt", "Mitarbeiter", "Aktion", "Objekt"]}
        empty="Keine Einträge für diese Filter."
        rowKeys={page.items.map((e) => e.id)}
        rows={page.items.map((e) => [
          <span key="t" className="text-sm whitespace-nowrap tabular-nums">
            {formatDateTime(e.createdAt)}
          </span>,
          <span key="a" className="text-sm">
            {e.actor || <span className="text-muted-foreground">System</span>}
          </span>,
          <span key="x" className="flex flex-col">
            <span className="text-sm">{label(e.action)}</span>
            <code className="text-xs text-muted-foreground">{e.action}</code>
          </span>,
          <code key="o" className="text-xs text-muted-foreground">
            {e.objectType} · {e.objectId.slice(-8)}
          </code>,
        ])}
      />
      {(page.nextBefore > 0 || pick("before")) && (
        <div className="flex justify-center gap-2">
          {pick("before") && (
            <Button
              variant="outline"
              nativeButton={false}
              render={
                <Link
                  href={`/settings?${new URLSearchParams({ tab: "audit", ...Object.fromEntries(Object.entries(filters).filter(([, v]) => v)) })}`}
                />
              }
            >
              Zu den neuesten
            </Button>
          )}
          {page.nextBefore > 0 && (
            <Button
              variant="outline"
              nativeButton={false}
              render={<Link href={`/settings?${older}`} />}
            >
              Ältere Einträge
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
