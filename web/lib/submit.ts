import "server-only"

import { PreviewCaptured } from "./preview"

import { refresh } from "next/cache"

import { ApiError } from "@/lib/api"
import type { FormState } from "@/lib/form"

const messages: Record<string, string> = {
  addon_state: "Das Add-on ist bereits gebucht oder nicht aktiv.",
  validation_failed: "Bitte prüfe die markierten Felder.",
  crm_record_conflict:
    "Der Datensatz wurde inzwischen geändert. Lade die Seite neu.",
  crm_record_referenced:
    "Dieser Datensatz ist noch verknüpft. Löse zuerst die Verknüpfungen.",
  version_stale:
    "Die Daten wurden zwischenzeitlich geändert. Bitte lade die Seite neu.",
  forbidden: "Dafür fehlt dir die Berechtigung.",
  idempotency_key_reused:
    "Dieses Formular wurde bereits gesendet. Bitte öffne es erneut.",
  customer_archived: "Der Kunde ist archiviert.",
  own_access: "Den eigenen Zugang kannst du nicht ändern.",
  subscription_online_only:
    "Diese Abonnementrechnung ist ausschließlich online zahlbar.",
  payment_card_pending:
    "Der Zahlungsanbieter hat die Karte noch nicht bestätigt. Prüfe die Einrichtung erneut.",
  payment_card_replacement_changed:
    "Die hinterlegte Karte hat sich geändert. Lade die Seite neu und bestätige den Kartenwechsel erneut.",
  payment_card_provider_error:
    "Der Zahlungsanbieter konnte den Vorgang gerade nicht abschließen.",
  payment_provider_not_configured: "Der Zahlungsanbieter ist nicht aktiv.",
  invoice_card_charge_pending:
    "Für diese Rechnung läuft bereits eine automatische Kartenzahlung.",
  hosted_payment_pending:
    "Für diese Rechnung läuft bereits eine Online-Zahlung. Warte, bis ihr Status bestätigt wurde.",
  card_refund_at_provider:
    "Diese Kartenzahlung muss direkt beim Zahlungsanbieter erstattet werden.",
  mailbox_service_unavailable:
    "Die Postfachverwaltung ist gerade nicht verfügbar. Bitte wende dich an den Support.",
  storage_order_open:
    "Für dieses Postfach gibt es schon eine offene Speicherbuchung. Du findest sie unter „Speicherbuchungen“.",
  storage_checkout_changed:
    "Die Bestellung konnte mit den angezeigten Daten nicht bestätigt werden. Prüfe die Bestelldaten erneut.",
  stalwart_disconnected: "Verbinde Stalwart unter Integrationen.",
  calendar_unavailable:
    "Der Kalender kann gerade nicht geprüft werden. Bitte versuche es in ein paar Minuten erneut.",
  outlook_not_configured:
    "Ein Admin muss Outlook zuerst unter Integrationen → Kalender verbinden.",
  outlook_unavailable: "Outlook ist auf diesem Server nicht eingerichtet.",
  stalwart_tenants_unsupported:
    "Dieser Stalwart-Server unterstützt das Anlegen von Tenants nicht.",
  stalwart_tenant_create_forbidden:
    "Der hinterlegte Stalwart-Zugang hat keine Berechtigung zum Anlegen von Tenants.",
  stalwart_tenant_create_unconfirmed:
    "Stalwart hat die Anlage nicht bestätigt. Aktualisiere die Liste vor einem erneuten Versuch.",
  access_active: "Der Zugang ist bereits aktiv.",
  access_disabled: "Der Zugang ist gesperrt.",
  invitation_invalid: "Die Einladung ist ungültig oder abgelaufen.",
  status_conflict:
    "Das ist im aktuellen Status nicht mehr möglich. Bitte lade die Seite neu.",
  quote_expired: "Das Angebot ist abgelaufen.",
  quote_changed:
    "Das Angebot wurde zwischenzeitlich geändert. Bitte lade die Seite neu.",
  approval_required: "Für diesen Betrag ist eine Freigabe nötig.",
  approval_not_required: "Für diesen Betrag ist keine Freigabe nötig.",
  self_approval: "Eigene Vorgänge kannst du nicht freigeben.",
  managed_by_sevdesk: "Die Stammdaten werden in sevDesk geführt.",
  quote_not_accepted: "Das Angebot ist noch nicht angenommen.",
  project_exists: "Zu diesem Angebot gibt es bereits ein Projekt.",
  time_invoiced: "Diese Zeit ist bereits abgerechnet.",
  billing_not_possible:
    "Das lässt sich gerade nicht abrechnen. Bitte lade die Seite neu.",
  billing_changed:
    "Zeiten oder Stundensatz haben sich geändert. Bitte lade die Seite neu.",
  billing_managed_externally: "Rechnungen werden in sevDesk ausgestellt.",
  invoice_buyer_incomplete:
    "Ergänze beim Kunden die vollständige Anschrift und E-Mail-Adresse für die Rechnung.",
  installment_already_processed: "Dieser Entwurf ist bereits abgerechnet.",
  not_archived: "Bitte zuerst archivieren.",
  retained:
    "Es gibt Daten, deren Aufbewahrungsfrist noch nicht abgelaufen ist.",
  infected: "Die Datei enthält Schadsoftware und wurde abgelehnt.",
  scan_failed: "Der Virenscan ist gerade nicht erreichbar.",
  in_use:
    "Es gibt noch Projekte, Tickets oder Dokumente. Bitte lösche sie zuerst.",
  archived: "Das ist archiviert und kann nicht geändert werden.",
  body_too_large: "Dateien dürfen zusammen höchstens 25 MB groß sein.",
  invalid_multipart: "Der Upload war unvollständig. Bitte versuche es erneut.",
  invalid_filename: "Der Dateiname ist ungültig.",
  project_completed: "Das Projekt ist abgeschlossen.",
  timer_running: "Es läuft bereits eine Zeiterfassung.",
  timer_changed: "Diese Zeiterfassung läuft nicht mehr.",
  no_timer: "Es läuft keine Zeiterfassung.",
  already_member: "Diese Identität gehört bereits zu diesem Kunden.",
  external_ref_exists:
    "Diese Mitarbeiternummer oder dieses externe Zeichen ist bereits vergeben.",
  print_checkout_changed:
    "Preis oder Zahlungsweg haben sich geändert. Bitte prüfe den Kauf erneut.",
  insufficient_credit:
    "Das Druckguthaben reicht nicht. Bitte lade auf dem Marktplatz Guthaben auf.",
  document_draft: "Das Dokument muss zuerst ausgestellt werden.",
  print_gateway_missing:
    "Für den Versand per Post muss ein Druck-Gateway eingerichtet sein (Drucken → Gateways).",
  outlook_mail_not_configured:
    "Für den Versand per E-Mail fehlt ein Postfach: Unter Integrationen → E-Mail das Dienstkonto verbinden und ein Absender-Postfach zuweisen oder dein eigenes Postfach verbinden.",
  sandbox_unavailable:
    "Im Testbereich nicht verfügbar. Schalte dafür den Testmodus aus.",
  not_sandbox: "Das geht nur im Testbereich.",
  letter_sent:
    "Dieses Schreiben wurde bereits versendet und kann nicht mehr bearbeitet werden.",
}

export function read(form: FormData, names: string[]): Record<string, string> {
  return Object.fromEntries(
    names.flatMap((name) => {
      const value = form.get(name)
      return typeof value === "string" ? [[name, value]] : []
    })
  )
}

export function idempotency(form: FormData) {
  return { "Idempotency-Key": String(form.get("idempotencyKey") ?? "") }
}

export async function submit(
  values: Record<string, string>,
  send: () => Promise<{ secret: string } | unknown>,
  // Was nach einem Fehler im Formular stehen bleibt, sonst values.
  keep = values,
  options: { refreshOnSuccess?: boolean } = {}
): Promise<FormState> {
  let result: unknown
  try {
    result = await send()
  } catch (error) {
    if (error instanceof PreviewCaptured) throw error
    if (!(error instanceof ApiError)) {
      console.error(error)
      return { error: "Die API ist nicht erreichbar.", values: keep }
    }
    const { code, errors } = error.problem
    return {
      // Felder, die das Formular nicht zeigt, stehen in der Meldung.
      error:
        error.problem.status === 413
          ? messages.body_too_large
          : code === "validation_failed" && Object.keys(keep).length === 0
            ? Object.values(errors ?? {}).join(" ")
            : (messages[code] ?? "Das hat nicht funktioniert."),
      errors,
      values: keep,
    }
  }
  if (options.refreshOnSuccess !== false) refresh()
  if (typeof result === "object" && result && "secret" in result) {
    return { ok: true, secret: String(result.secret) }
  }
  return { ok: true }
}
