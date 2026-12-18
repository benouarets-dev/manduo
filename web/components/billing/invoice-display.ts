import type { Invoice } from "@/lib/api"

export function isEditableInvoice(invoice: Invoice) {
  return (
    invoice.status === "draft" &&
    invoice.issuer === "manduo" &&
    ["invoice", "advance", "partial", "installment"].includes(invoice.type)
  )
}

export function canRemindInvoice(invoice: Invoice) {
  return (
    invoice.overdue &&
    (invoice.status === "open" || invoice.status === "partially_paid") &&
    invoice.type !== "cancellation" &&
    invoice.type !== "credit_note" &&
    invoice.grossCents > invoice.paidCents
  )
}

export function invoicePDF(invoice: Invoice) {
  if (
    invoice.hasDocument &&
    invoice.issuer === "manduo" &&
    invoice.status !== "draft"
  ) {
    return `/invoices/${invoice.id}/zugferd`
  }
  if (invoice.issuer === "manduo" || invoice.hasDocument) {
    return `/invoices/${invoice.id}/pdf`
  }
  return undefined
}

export function invoiceXML(invoice: Invoice) {
  if (invoice.status !== "draft") {
    return `/invoices/${invoice.id}/xrechnung`
  }
  return undefined
}

export const invoiceTypes: Record<Invoice["type"], string> = {
  invoice: "Rechnung",
  advance: "Abschlagsrechnung",
  partial: "Teilrechnung",
  installment: "Ratenrechnung",
  final: "Schlussrechnung",
  cancellation: "Stornorechnung",
  credit_note: "Gutschrift",
}
