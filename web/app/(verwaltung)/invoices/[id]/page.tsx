import { InvoicePayments } from "@/components/billing/invoice-payments"
import { DownloadIcon, PencilIcon, ReceiptTextIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"

import {
  DocumentFactsCard,
  BillingDocumentPositions,
} from "@/components/billing/document-detail-cards"
import { DocumentDetailLayout } from "@/components/billing/document-detail-layout"
import {
  canRemindInvoice,
  invoicePDF,
  invoiceXML,
  isEditableInvoice,
} from "@/components/billing/invoice-display"
import { InvoiceHeaderActions } from "@/components/billing/invoice-header-actions"
import { invoiceTypes, InvoiceStatus } from "@/components/billing/invoice-list"
import { InvoiceReminderDialog } from "@/components/billing/invoice-reminder-dialog"
import { PdfDocumentViewer } from "@/components/billing/pdf-document-viewer"
import {
  documentFacts,
  documentPositions,
} from "@/components/billing/positions"
import { PageHeader } from "@/components/page-header"
import { deliveryDefaults } from "@/lib/document-delivery"
import { Button } from "@/components/ui/button"
import {
  api,
  load,
  type Customer,
  type Invoice,
  type InvoicePayment,
  type InvoiceReminder,
  type Me,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatAmount } from "@/lib/money"
import { canBill, canManage, optionalFeature } from "@/lib/roles"
import { ObjectProperties } from "@/components/objects/object-properties"

export const metadata: Metadata = { title: "Rechnung" }
const reminderLabels = ["Zahlungserinnerung", "1. Mahnung", "Letzte Mahnung"]

export default async function Page({ params }: PageProps<"/invoices/[id]">) {
  const { id } = await params
  if (!/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(id)) notFound()
  const [invoice, me] = await Promise.all([
    load(api<Invoice>(`/v1/invoices/${encodeURIComponent(id)}`)),
    api<Me>("/v1/me"),
  ])
  const draft = invoice.status === "draft"
  const canEdit = !me.managed && canBill(me) && isEditableInvoice(invoice)
  const canRemind = !me.managed && canBill(me) && canRemindInvoice(invoice)
  const reminderList = draft
    ? null
    : await optionalFeature(
        api<{ items: InvoiceReminder[] }>(
          `/v1/invoices/${encodeURIComponent(id)}/reminders`
        )
      )
  const reminders = reminderList?.items ?? []
  // Zahlungsbuch (EÜR): nur mit Abrechnungsrecht sichtbar.
  const paymentList =
    draft || !canBill(me)
      ? null
      : await optionalFeature(
          api<{ items: InvoicePayment[] }>(
            `/v1/invoices/${encodeURIComponent(id)}/payments`
          )
        )
  const nextLevel = (reminders.at(-1)?.level ?? 0) + 1
  const nextLabel = reminderLabels[nextLevel - 1]
  const canCreateReminder = Boolean(canRemind && reminderList && nextLabel)
  const customer =
    canCreateReminder && nextLevel === 2
      ? await optionalFeature(
          api<Customer>(
            `/v1/customers/${encodeURIComponent(invoice.customerId)}`
          )
        )
      : null
  const type = invoiceTypes[invoice.type]
  const pdf = invoicePDF(invoice)
  const canDeliver =
    canBill(me) &&
    (draft ? canEdit : invoice.status !== "cancelled" && Boolean(pdf))
  const delivery = canDeliver
    ? {
        draft,
        label: type,
        // Nach dem Ausstellen liegt das archivierte PDF vor.
        pdfUrl:
          invoice.issuer === "manduo"
            ? `/invoices/${encodeURIComponent(id)}/zugferd`
            : (pdf ?? ""),
        ...(await deliveryDefaults({
          kind: "invoice",
          label: type,
          number: draft ? null : invoice.number,
          date: invoice.date,
          dueDate: invoice.dueDate,
          customerId: invoice.customerId,
          me,
        })),
      }
    : undefined

  const { positions, totals, taxNote } = documentPositions(invoice, {
    showLineTax: true,
  })

  return (
    <>
      <PageHeader icon={ReceiptTextIcon} title={invoice.title || type}>
        {canEdit && (
          <Button
            variant="outline"
            className="px-2.5"
            nativeButton={false}
            render={<Link href={`/invoices?edit=${id}`} />}
          >
            <PencilIcon aria-hidden /> Bearbeiten
          </Button>
        )}
        <InvoiceHeaderActions
          id={id}
          canIssue={canEdit}
          pdf={pdf}
          xml={invoiceXML(invoice)}
          delivery={delivery}
        />
      </PageHeader>
      <DocumentDetailLayout
        panel={
          <DocumentFactsCard
            label="Rechnungsdetails"
            title="Details"
            footer={
              <ObjectProperties
                object="invoices"
                id={id}
                canManage={canManage(me)}
                compact
              />
            }
            facts={[
              {
                label: "Kunde",
                value: (
                  <Link
                    href={`/customers/${invoice.customerId}`}
                    className="underline-offset-4 hover:underline"
                  >
                    {invoice.customer}
                  </Link>
                ),
              },
              {
                label: "Betrag",
                value: formatAmount(invoice.grossCents, invoice.currency),
              },
              ...(invoice.paidCents > 0 &&
              invoice.paidCents < invoice.grossCents
                ? [
                    {
                      label: "Offen",
                      value: formatAmount(
                        invoice.grossCents - invoice.paidCents,
                        invoice.currency
                      ),
                    },
                  ]
                : []),
              ...(invoice.number
                ? [{ label: "Rechnungsnummer", value: invoice.number }]
                : []),
              { label: "Status", value: <InvoiceStatus invoice={invoice} /> },
              { label: "Rechnungsart", value: type },
              ...documentFacts(invoice),
            ]}
          />
        }
        preview={
          pdf ? (
            <PdfDocumentViewer
              src={pdf}
              title="Rechnungsvorschau"
              badge={
                invoice.issuer === "sevdesk"
                  ? "sevDesk"
                  : draft
                    ? "Entwurf"
                    : undefined
              }
              showDownload={false}
            />
          ) : (
            <p className="rounded-xl border border-dashed p-6 text-sm text-muted-foreground">
              Für diese Rechnung ist noch kein PDF verfügbar.
            </p>
          )
        }
      >
        <BillingDocumentPositions
          label="Rechnungssummen"
          positions={positions}
          totals={totals}
          taxNote={taxNote}
        />
        <InvoicePayments
          invoiceId={id}
          currency={invoice.currency}
          payments={paymentList?.items ?? []}
          canEdit={!me.managed && canBill(me)}
        />
        {(canCreateReminder || reminders.length > 0) && (
          <section
            id="reminders"
            className="scroll-mt-20 rounded-xl border bg-card"
          >
            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
              <h2 className="text-sm font-semibold">Mahnungen</h2>
              {canCreateReminder && (
                <InvoiceReminderDialog
                  key={nextLevel}
                  invoiceId={id}
                  invoiceNumber={invoice.number}
                  level={nextLevel}
                  label={nextLabel}
                  canAddDefaultCharge={
                    customer?.kind === "organization" &&
                    invoice.currency === "EUR"
                  }
                />
              )}
            </div>
            {reminders.length > 0 && (
              <ul className="divide-y border-t">
                {reminders.map((reminder) => (
                  <li
                    key={reminder.id}
                    className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="font-medium">
                        {reminderLabels[reminder.level - 1]}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {reminder.number} · {formatDate(reminder.date)}
                      </div>
                    </div>
                    <span className="tabular-nums">
                      {formatAmount(reminder.totalCents, invoice.currency)}
                    </span>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      nativeButton={false}
                      aria-label={`${reminderLabels[reminder.level - 1]} als PDF herunterladen`}
                      title="PDF herunterladen"
                      render={
                        <a
                          href={`/invoices/${id}/reminders/${reminder.id}/pdf`}
                          download
                        />
                      }
                    >
                      <DownloadIcon />
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}
      </DocumentDetailLayout>
    </>
  )
}
