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
  ["object.", "Datenmodell"],
  ["app.", "Apps"],
  ["article_category.", "Artikelkategorien"],
  ["article.", "Artikel"],
  ["automation.", "Automatisierungen"],
  ["booking_availability.", "Verfügbarkeit"],
  ["booking_event_type.", "Terminarten"],
  ["booking.", "Termine"],
  ["brand_kit.", "Brand-Kit"],
  ["branding.", "Branding"],
  ["billing.", "Abrechnung"],
  ["cost_center.", "Kostenstellen"],
  ["datev.", "DATEV"],
  ["document_folder.", "Ordner"],
  ["docuseal.", "DocuSeal"],
  ["letter.", "Geschäftsbriefe"],
  ["member.", "Mitarbeiter"],
  ["onboarding.", "Einrichtung"],
  ["payment_card.", "Zahlungskarte"],
  ["payment_provider.", "Zahlungsanbieter"],
  ["payment.", "Online-Zahlungen"],
  ["portal_legal.", "Rechtstexte"],
  ["rate.", "Stundensatz"],
  ["recurring_invoice.", "Abo-Rechnungen"],
  ["reporting_dashboard.", "Auswertungen"],
  ["analytics_site.", "Websites"],
  ["task.", "Aufgaben"],
  ["tenant.", "Mandant"],
  ["user.", "Benutzer"],
  ["webhook.", "Webhooks"],
  ["crm.", "CRM"],
  ["form.", "Formulare"],
  ["request.", "Anfragen"],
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
  enabled: "eingeschaltet",
  disabled: "ausgeschaltet",
  activated: "aktiviert",
  deactivated: "deaktiviert",
  started: "gestartet",
  completed: "abgeschlossen",
  invited: "eingeladen",
  replied: "beantwortet",
  closed: "geschlossen",
  moved: "verschoben",
  paid: "bezahlt",
  delivered: "zugestellt",
  configured: "eingerichtet",
  disconnected: "getrennt",
  tested: "getestet",
  favorited: "als Favorit markiert",
  submitted: "abgesendet",
  settled: "verbucht",
  field_created: "Feld angelegt",
  field_updated: "Feld geändert",
  field_deleted: "Feld gelöscht",
  fields_ordered: "Felder sortiert",
  values_updated: "Felder geändert",
  note_created: "Notiz angelegt",
  profile_updated: "Profil geändert",
  draft_created: "Entwurf angelegt",
  draft_updated: "Entwurf geändert",
  draft_deleted: "Entwurf gelöscht",
  reminder_created: "Mahnung angelegt",
  documents_reissued: "Belege neu erzeugt",
  external_ref_updated: "Zeichen geändert",
  transfer_exported: "Umzugsarchiv exportiert",
  credentials_rotated: "Zugangsdaten erneuert",
  record_created: "Datensatz angelegt",
  record_updated: "Datensatz geändert",
  calendar_added: "Kalender hinzugefügt",
  personal_connected: "persönlich verbunden",
  shared_connected: "gemeinsam verbunden",
  mail_sender_set: "Absender gesetzt",
  mail_sender_name_set: "Absendername gesetzt",
  mail_signature_set: "Signatur gesetzt",
  mail_inbox_sync: "Posteingang-Abgleich geändert",
  imprint_updated: "Impressum geändert",
  privacy_updated: "Datenschutz geändert",
  terms_updated: "AGB geändert",
  profit_tax_updated: "Steuersatz geändert",
  payment_method_updated: "Zahlungsart geändert",
  subscription_payment_updated: "Abo-Zahlung geändert",
  signature_fields_updated: "Signaturfelder geändert",
  card_collected: "Karte hinterlegt",
  checkout_created: "Bezahlvorgang gestartet",
}

/** Objektarten im Protokoll auf Deutsch. */
const objectTypes: Record<string, string> = {
  customer: "Kunde",
  customers: "Kunden",
  contact: "Kontakt",
  invoice: "Rechnung",
  quote: "Angebot",
  order: "Auftrag",
  project: "Projekt",
  projects: "Projekte",
  task: "Aufgabe",
  ticket: "Ticket",
  tickets: "Tickets",
  document: "Dokument",
  document_folder: "Ordner",
  business_letter: "Geschäftsbrief",
  expense: "Ausgabe",
  bank_transaction: "Zahlung",
  article: "Artikel",
  article_category: "Kategorie",
  automation: "Automatisierung",
  booking: "Termin",
  booking_event_type: "Terminart",
  api_key: "API-Schlüssel",
  webhook: "Webhook",
  tenant: "Mandant",
  user: "Benutzer",
  membership: "Mitarbeiter",
  payment_account: "Zahlungskonto",
  cost_center: "Kostenstelle",
  print_job: "Druckauftrag",
  analytics_site: "Website",
  reporting_dashboard: "Dashboard",
  recurring_invoice: "Abo-Rechnung",
}

/** Lesbare Bezeichnung: „invoice.payment_recorded“ wird „Rechnungen: Zahlung erfasst“. */
function label(action: string) {
  const area = auditAreas.find(([prefix]) => action.startsWith(prefix))
  const rest = action.slice(action.indexOf(".") + 1)
  const verb =
    verbs[rest] ?? verbs[rest.split(".")[0]] ?? rest.replaceAll(/[_.]/g, " ")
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
          // Der technische Schlüssel bleibt als Tooltip für Rückfragen erhalten.
          <span key="x" className="text-sm" title={e.action}>
            {label(e.action)}
          </span>,
          <span key="o" className="text-sm whitespace-nowrap">
            {objectTypes[e.objectType] ?? e.objectType}{" "}
            <code className="text-xs text-muted-foreground">
              {e.objectId.slice(-8)}
            </code>
          </span>,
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
