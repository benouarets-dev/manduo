"use server"

import { revalidatePath } from "next/cache"

import { invoiceTypes } from "@/components/billing/invoice-display"
import { api, type Invoice, type Me } from "@/lib/api"
import { deliveryDefaults, loadMailOverview } from "@/lib/document-delivery"
import { canBill } from "@/lib/roles"

export type BulkDeliveryResult = {
  error?: string
  sent: number
  /** Nicht versendete Rechnungen mit Grund, etwa „Entwurf“ oder „keine E-Mail-Adresse“. */
  skipped: { label: string; reason: string }[]
}

/**
 * Versendet ausgestellte Rechnungen einzeln per E-Mail an die Adresse aus den
 * Stammdaten, mit dem Standardtext wie beim Einzelversand. Entwürfe werden
 * bewusst nicht ausgestellt (das ist endgültig); sie stehen in `skipped`.
 */
export async function bulkDeliverInvoices(
  ids: string[]
): Promise<BulkDeliveryResult> {
  if (ids.length === 0 || ids.length > 100)
    return {
      error: "Bitte 1 bis 100 Rechnungen auswählen.",
      sent: 0,
      skipped: [],
    }
  const [me, mail] = await Promise.all([api<Me>("/v1/me"), loadMailOverview()])
  if (!canBill(me))
    return { error: "Dafür fehlt die Berechtigung.", sent: 0, skipped: [] }

  let sent = 0
  const skipped: BulkDeliveryResult["skipped"] = []
  for (const id of ids) {
    const invoice = await api<Invoice>(
      `/v1/invoices/${encodeURIComponent(id)}`
    ).catch(() => null)
    if (!invoice) {
      skipped.push({ label: "Unbekannte Rechnung", reason: "nicht gefunden" })
      continue
    }
    const type = invoiceTypes[invoice.type]
    const label = `${type} ${invoice.number ?? "(Entwurf)"}`
    if (invoice.status === "draft") {
      skipped.push({ label, reason: "noch nicht ausgestellt" })
      continue
    }
    if (invoice.status === "cancelled") {
      skipped.push({ label, reason: "storniert" })
      continue
    }
    const defaults = await deliveryDefaults({
      kind: "invoice",
      label: type,
      number: invoice.number,
      date: invoice.date,
      dueDate: invoice.dueDate,
      customerId: invoice.customerId,
      me,
      mail,
    })
    const sender = defaults.email.senders[0]
    if (!sender) {
      return {
        error:
          "Kein Postfach für den Versand verbunden. Bitte unter Integrationen › E-Mail einrichten.",
        sent,
        skipped,
      }
    }
    if (!defaults.email.to) {
      skipped.push({ label, reason: "keine E-Mail-Adresse beim Kunden" })
      continue
    }
    try {
      await api(`/v1/invoices/${encodeURIComponent(id)}/deliver`, {
        method: "POST",
        body: {
          channel: "email",
          to: [defaults.email.to],
          subject: defaults.email.subject,
          message: defaults.email.message,
          from: sender.value,
        },
      })
      sent++
    } catch {
      skipped.push({ label, reason: "Versand fehlgeschlagen" })
    }
  }
  revalidatePath("/invoices")
  return { sent, skipped }
}
