import { InvoiceBulkBar } from "@/components/billing/invoice-bulk-bar"
import { BulkSelection } from "@/components/bulk-selection"
import {
  DownloadIcon,
  FileSpreadsheetIcon,
  ReceiptTextIcon,
} from "lucide-react"
import Link from "next/link"

import { InvoiceAutoEdit } from "./invoice-auto-edit"
import { InvoiceCreateButtonGroup } from "./invoice-create-button-group"
import { invoiceTypes, isEditableInvoice } from "./invoice-display"
import { InvoiceRowMenu } from "./invoice-row-menu"
import { PortalPayButton } from "./portal-pay-button"
import type { PreviewCustomer } from "@/components/billing/document-live-preview"
import {
  documentFacts,
  documentPositions,
} from "@/components/billing/positions"
import { DataTable } from "@/components/data-table"
import { IconTip } from "@/components/icon-tip"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { InvoiceNav } from "@/components/billing/invoice-nav"
import { Pager } from "@/components/pager"
import { PositionsDialog } from "@/components/positions-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type {
  Article,
  Branding,
  Invoice,
  InvoicePage,
  Member,
  Quote,
  SignedAgreement,
  TaxSettings,
} from "@/lib/api"
import { formatDate, todayISO } from "@/lib/dates"
import { formatAmount } from "@/lib/money"

export { invoiceTypes }

const statuses = {
  draft: ["Entwurf", "outline"],
  open: ["Offen", "default"],
  partially_paid: ["Teilweise bezahlt", "warning"],
  paid: ["Bezahlt", "success"],
  cancelled: ["Storniert", "secondary"],
} as const

export function InvoiceStatus({ invoice }: { invoice: Invoice }) {
  if (invoice.overdue) return <Badge variant="destructive">Überfällig</Badge>
  // Am Fälligkeitstag selbst ist die Rechnung fällig, ab dem Folgetag überfällig.
  if (
    (invoice.status === "open" || invoice.status === "partially_paid") &&
    invoice.dueDate?.slice(0, 10) === todayISO()
  ) {
    return <Badge variant="destructive">Fällig</Badge>
  }
  if (invoice.type === "cancellation" && invoice.status === "paid") {
    return <Badge variant="secondary">Verrechnet</Badge>
  }
  const [label, variant] = statuses[invoice.status]
  return <Badge variant={variant}>{label}</Badge>
}

export function InvoiceList({
  page,
  description,
  staff,
  canCreate,
  canPayOnline,
  customers,
  articles,
  quotes,
  members,
  taxSettings,
  branding,
  ourRef,
  nextInvoiceNumber,
  nextCreditNoteNumber,
  signedAgreements = [],
  initialEditInvoice,
  database,
}: {
  page: InvoicePage
  description?: string
  staff?: boolean
  canCreate?: boolean
  canPayOnline?: boolean
  customers?: PreviewCustomer[]
  articles?: Article[]
  quotes?: Quote[]
  members?: Member[]
  taxSettings?: TaxSettings | null
  branding?: Branding | null
  ourRef?: string | null
  nextInvoiceNumber?: string | null
  nextCreditNoteNumber?: string | null
  signedAgreements?: SignedAgreement[]
  initialEditInvoice?: Invoice | null
  /** Bettet die Liste als ersten Reiter in Datenbank-Ansichten ein (Verwaltung). */
  database?: (list: React.ReactNode) => React.ReactNode
}) {
  const list = (
    <>
      {staff && <InvoiceNav active="invoices" />}
      <BulkSelection>
        <ListView>
          <ListToolbar list="invoices" />
          {staff && <InvoiceBulkBar canDeliver={Boolean(canCreate)} />}
          <DataTable
            selectable={staff}
            rowKeys={page.items.map((invoice) => invoice.id)}
            compact={staff}
            numericColumns={staff ? [3, 4] : undefined}
            columns={
              staff
                ? [
                    "Nummer",
                    "Titel",
                    "Kunde",
                    "Netto",
                    "Brutto",
                    "Fällig bis",
                    "Status",
                    "",
                  ]
                : [
                    "Nummer",
                    "Art",
                    "Datum",
                    "Fällig",
                    "Brutto",
                    "Bezahlt",
                    "Status",
                    "",
                  ]
            }
            empty="Noch keine Rechnungen."
            rows={page.items.map((invoice) => [
              staff ? (
                <Link
                  key="n"
                  href={`/invoices/${invoice.id}`}
                  className="font-medium whitespace-nowrap text-link hover:underline"
                >
                  {invoice.number || "Entwurf"}
                </Link>
              ) : (
                <span key="n" className="font-medium">
                  {invoice.number || "Entwurf"}
                </span>
              ),
              staff ? (
                <div
                  key="title"
                  className="flex min-h-9.5 flex-col justify-center gap-0.5 whitespace-nowrap"
                >
                  <span className="leading-5 font-medium">
                    {invoice.title || invoiceTypes[invoice.type]}
                  </span>
                  {invoice.title && (
                    <span className="text-xs leading-4 text-muted-foreground">
                      {invoiceTypes[invoice.type]}
                    </span>
                  )}
                </div>
              ) : (
                invoiceTypes[invoice.type]
              ),
              ...(staff
                ? [
                    <Link
                      key="c"
                      href={`/customers/${invoice.customerId}`}
                      className="whitespace-nowrap text-link hover:underline"
                    >
                      {invoice.customer}
                    </Link>,
                  ]
                : []),
              ...(staff
                ? [
                    formatAmount(invoice.netCents, invoice.currency),
                    formatAmount(invoice.grossCents, invoice.currency),
                    invoice.dueDate ? formatDate(invoice.dueDate) : "–",
                  ]
                : [
                    formatDate(invoice.date),
                    invoice.dueDate ? formatDate(invoice.dueDate) : "–",
                    formatAmount(invoice.grossCents, invoice.currency),
                    formatAmount(invoice.paidCents, invoice.currency),
                  ]),
              <InvoiceStatus key="s" invoice={invoice} />,
              staff ? (
                <InvoiceRowMenu
                  key="actions"
                  invoice={invoice}
                  canCreate={Boolean(canCreate)}
                  canEdit={Boolean(customers?.length)}
                />
              ) : (
                <div key="actions" className="flex justify-end gap-1">
                  <PositionsDialog
                    {...documentPositions(invoice)}
                    title={invoice.number || "Entwurf"}
                    description={invoice.title}
                    status={<InvoiceStatus invoice={invoice} />}
                    facts={documentFacts(invoice, staff)}
                    previewSrc={
                      invoice.hasDocument
                        ? invoice.issuer === "manduo"
                          ? `/invoices/${invoice.id}/zugferd`
                          : `/invoices/${invoice.id}/pdf`
                        : undefined
                    }
                    previewBadge={
                      invoice.issuer === "sevdesk"
                        ? "sevDesk-Originaldokument"
                        : "ZUGFeRD-PDF"
                    }
                    download={
                      invoice.hasDocument
                        ? invoice.issuer === "manduo"
                          ? `/invoices/${invoice.id}/zugferd`
                          : `/invoices/${invoice.id}/pdf`
                        : undefined
                    }
                  />
                  {canPayOnline &&
                    invoice.type !== "cancellation" &&
                    invoice.type !== "credit_note" &&
                    (invoice.status === "open" ||
                      invoice.status === "partially_paid") &&
                    invoice.grossCents > invoice.paidCents && (
                      <PortalPayButton
                        invoiceId={invoice.id}
                        number={invoice.number || "Rechnung"}
                      />
                    )}
                  {invoice.hasDocument && (
                    <IconTip
                      label={
                        invoice.issuer === "manduo"
                          ? `${invoice.number} als ZUGFeRD-PDF herunterladen`
                          : `${invoice.number} herunterladen`
                      }
                    >
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        nativeButton={false}
                        render={
                          <a
                            href={
                              invoice.issuer === "manduo"
                                ? `/invoices/${invoice.id}/zugferd`
                                : `/invoices/${invoice.id}/pdf`
                            }
                            download
                          />
                        }
                      >
                        <DownloadIcon />
                      </Button>
                    </IconTip>
                  )}
                </div>
              ),
            ])}
          />
          <Pager total={page.total} />
        </ListView>
      </BulkSelection>
    </>
  )
  return (
    <>
      {staff &&
        canCreate &&
        initialEditInvoice &&
        isEditableInvoice(initialEditInvoice) &&
        customers &&
        customers.length > 0 && (
          <InvoiceAutoEdit
            invoice={initialEditInvoice}
            customers={customers}
            articles={articles}
            quotes={quotes}
            existingInvoices={page.items}
            members={members}
            taxSettings={taxSettings}
            branding={branding}
            ourRef={ourRef}
            nextInvoiceNumber={nextInvoiceNumber}
            nextCreditNoteNumber={nextCreditNoteNumber}
            signedAgreements={signedAgreements}
          />
        )}
      <PageHeader
        icon={ReceiptTextIcon}
        title="Rechnungen"
        description={description}
      >
        {staff && (
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href="/invoices/datev?chart=SKR03" download />}
          >
            <FileSpreadsheetIcon />
            DATEV-Export
          </Button>
        )}
        {staff && (
          <InvoiceCreateButtonGroup
            customers={customers ?? []}
            canCreate={Boolean(canCreate && customers?.length)}
            articles={articles}
            quotes={quotes}
            existingInvoices={page.items}
            members={members}
            taxSettings={taxSettings}
            branding={branding}
            ourRef={ourRef}
            nextInvoiceNumber={nextInvoiceNumber}
            nextCreditNoteNumber={nextCreditNoteNumber}
            signedAgreements={signedAgreements}
          />
        )}
      </PageHeader>
      {database ? database(list) : list}
    </>
  )
}
