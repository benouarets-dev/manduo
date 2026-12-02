import { DownloadIcon, ReceiptTextIcon, RotateCwIcon } from "lucide-react"
import Link from "next/link"

import { ActionForm } from "@/components/action-form"
import { retryPortalCardPayment } from "@/components/billing/actions"
import { PortalPayButton } from "@/components/billing/portal-pay-button"
import {
  documentFacts,
  documentPositions,
} from "@/components/billing/positions"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { PositionsDialog } from "@/components/positions-dialog"
import { QuoteStatus } from "@/components/sales/status"
import { WithdrawalDialog } from "@/components/sales/withdrawal-dialog"
import type { PaymentProviderList } from "@/components/settings/actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { api, type PortalMe, type PortalRecordPage } from "@/lib/api"
import { formatDate, todayISO } from "@/lib/dates"
import { formatAmount, formatCents } from "@/lib/money"
import { pageQuery, type Params } from "@/lib/paging"
import { canOrder, canSeeInvoices } from "@/lib/portal"
import { optionalFeature } from "@/lib/roles"

const labels = { quote: "Angebot", order: "Auftrag", invoice: "Rechnung" }
const statuses: Record<string, string> = {
  open: "Offen",
  accepted: "Angenommen",
  declined: "Abgelehnt",
  paid: "Bezahlt",
  partially_paid: "Teilweise bezahlt",
  cancelled: "Storniert",
}

export async function PortalRecords({
  me,
  params,
  kind,
}: {
  me: PortalMe
  params: Params
  kind?: "quote" | "invoice"
}) {
  const showInvoices = canSeeInvoices(me)
  const list =
    kind === "invoice"
      ? "portalInvoices"
      : kind === "quote"
        ? "portalBillingRecords"
        : showInvoices
          ? "customerSales"
          : "portalOffers"
  const query = new URLSearchParams(pageQuery(params, list))
  if (kind) query.set("kind", kind)
  const [page, providers] = await Promise.all([
    api<PortalRecordPage>(`/v1/portal/records?${query}`),
    showInvoices && kind !== "quote"
      ? optionalFeature(
          api<PaymentProviderList>("/v1/portal/payment-providers")
        )
      : null,
  ])

  return (
    <>
      <PageHeader
        icon={ReceiptTextIcon}
        title={
          kind === "quote"
            ? "Angebote"
            : kind === "invoice"
              ? "Rechnungen"
              : "Abrechnung"
        }
      />
      <ListView>
        <ListToolbar list={list} />
        <DataTable
          columns={["Vorgang", "Art", "Datum", "Status", "Brutto", ""]}
          empty={
            kind === "quote"
              ? "Keine passenden Angebote."
              : kind === "invoice"
                ? "Keine passenden Rechnungen."
                : "Keine passenden Vorgänge."
          }
          rows={page.items.flatMap(
            ({ id, date, kind, quote, order, billing }) => {
              const record = quote ?? order ?? billing
              if (!record) return []
              const target = kind === "quote" ? id : order?.quoteId
              const document = kind === "invoice" ? billing : undefined
              const billingDue =
                !!billing &&
                (billing.status === "open" ||
                  billing.status === "partially_paid") &&
                billing.dueDate?.slice(0, 10) === todayISO()
              const cardCharge = document?.cardChargeState
              const canRetryCard =
                me.contact.role === "admin" &&
                (cardCharge === "failed" || cardCharge === "skipped") &&
                document &&
                ["open", "partially_paid"].includes(document.status)
              const cardInProgress =
                cardCharge === "submitting" ||
                cardCharge === "pending" ||
                cardCharge === "review"
              const pdf = document?.hasDocument
                ? `/invoices/${id}/${document.issuer === "manduo" ? "zugferd" : "pdf"}`
                : undefined
              const status = quote ? (
                <QuoteStatus quote={quote} />
              ) : (
                <Badge
                  variant={
                    billing?.overdue || billingDue ? "destructive" : "secondary"
                  }
                >
                  {order
                    ? {
                        active: "Angenommen",
                        completed: "Abgeschlossen",
                        cancelled: "Storniert",
                        withdrawn: "Widerrufen",
                      }[order.status]
                    : billing?.overdue
                      ? "Überfällig"
                      : billingDue
                        ? "Fällig"
                        : (statuses[billing?.status ?? ""] ?? billing?.status)}
                </Badge>
              )
              return [
                [
                  <div key="title" className="min-w-32 whitespace-normal">
                    {target ? (
                      <Link
                        href={`/quotes/${target}`}
                        className="font-medium text-kumo-link hover:underline"
                      >
                        {record.title || labels[kind]}
                      </Link>
                    ) : (
                      <span className="font-medium">
                        {record.title || labels[kind]}
                      </span>
                    )}
                    {record.number && (
                      <div className="text-xs text-muted-foreground">
                        {record.number}
                      </div>
                    )}
                    {order && (
                      <div className="text-xs text-muted-foreground">
                        Erteilt von {order.acceptedBy}
                        {order.approvedBy &&
                          ` · Freigabe durch ${order.approvedBy}`}
                      </div>
                    )}
                  </div>,
                  <Badge key="kind" variant="outline">
                    {labels[kind]}
                  </Badge>,
                  <div key="date">
                    {formatDate(date)}
                    {billing?.dueDate && kind === "invoice" && (
                      <div className="text-xs text-muted-foreground">
                        Fällig am {formatDate(billing.dueDate)}
                      </div>
                    )}
                  </div>,
                  <span key="status">{status}</span>,
                  billing ? (
                    <div key="amount">
                      {formatAmount(billing.grossCents, billing.currency)}
                      {document &&
                        (document.status === "open" ||
                          document.status === "partially_paid") &&
                        !["cancellation", "credit_note"].includes(
                          document.type
                        ) && (
                          <div className="mt-1">
                            <Badge variant="outline">
                              {document.subscriptionInvoice
                                ? document.sepaTransferAllowed
                                  ? "Abo · Online oder SEPA"
                                  : "Abo · Nur online"
                                : "SEPA-Überweisung"}
                            </Badge>
                          </div>
                        )}
                      {document && document.paidCents > 0 && (
                        <div className="text-xs text-muted-foreground">
                          Bezahlt{" "}
                          {formatAmount(document.paidCents, document.currency)}
                        </div>
                      )}
                    </div>
                  ) : (
                    formatCents(
                      quote?.totals.grossCents ?? order?.totals.grossCents ?? 0
                    )
                  ),
                  <div key="actions" className="flex items-center gap-1">
                    {cardInProgress && (
                      <Badge variant="secondary">
                        {cardCharge === "review"
                          ? "Kartenzahlung in Prüfung"
                          : "Kartenzahlung läuft"}
                      </Badge>
                    )}
                    {cardCharge === "failed" &&
                      document &&
                      ["open", "partially_paid"].includes(document.status) && (
                        <span className="text-xs text-muted-foreground">
                          Automatische Kartenzahlung fehlgeschlagen
                        </span>
                      )}
                    {document?.subscriptionInvoice &&
                      !cardInProgress &&
                      !document.sepaTransferAllowed &&
                      (providers?.items.length ?? 0) === 0 &&
                      ["open", "partially_paid"].includes(document.status) &&
                      document.grossCents > document.paidCents && (
                        <span className="text-xs text-muted-foreground">
                          Online-Zahlung derzeit nicht verfügbar
                        </span>
                      )}
                    {document && (
                      <PositionsDialog
                        {...documentPositions(document)}
                        title={document.number || "Rechnung"}
                        description={document.title}
                        status={status}
                        facts={documentFacts(document, false)}
                        previewSrc={pdf}
                        download={pdf}
                      />
                    )}
                    {canRetryCard && (
                      <ActionForm
                        action={retryPortalCardPayment.bind(null, id)}
                        submit="Kartenzahlung erneut starten"
                        icon={<RotateCwIcon />}
                        confirm={`Den offenen Betrag für ${document.number || "diese Rechnung"} jetzt mit der hinterlegten Karte bezahlen?`}
                        confirmVariant="default"
                      />
                    )}
                    {document &&
                      !canRetryCard &&
                      !cardInProgress &&
                      (providers?.items.length ?? 0) > 0 &&
                      !["cancellation", "credit_note"].includes(
                        document.type
                      ) &&
                      ["open", "partially_paid"].includes(document.status) &&
                      document.grossCents > document.paidCents && (
                        <PortalPayButton
                          invoiceId={id}
                          number={document.number || "Rechnung"}
                        />
                      )}
                    {order?.withdrawable && canOrder(me) && (
                      <WithdrawalDialog
                        orderId={id}
                        orderNumber={order.number}
                        orderTitle={order.title}
                      />
                    )}
                    {order?.withdrawalReceiptCode && (
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label="Widerrufsbestätigung herunterladen"
                        nativeButton={false}
                        render={
                          <a
                            href={`/orders/${id}/withdrawal/confirmation`}
                            download
                          />
                        }
                      >
                        <DownloadIcon aria-hidden />
                      </Button>
                    )}
                  </div>,
                ],
              ]
            }
          )}
        />
        <Pager total={page.total} />
      </ListView>
    </>
  )
}
