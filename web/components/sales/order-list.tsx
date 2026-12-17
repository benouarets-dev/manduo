import { ClipboardCheckIcon, DownloadIcon } from "lucide-react"
import Link from "next/link"

import { OrderRowMenu } from "./order-row-menu"
import { RowDialogs } from "@/components/row-dialogs"
import { WithdrawalDialog } from "./withdrawal-dialog"
import { DataTable } from "@/components/data-table"
import { DetailFields, DetailsSheet } from "@/components/details-sheet"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { Order, OrderPage } from "@/lib/api"
import { formatBerlinDate, formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"

const linkClass = "text-link hover:underline"

export function OrderList({
  page,
  description,
  staff,
  database,
}: {
  page: OrderPage
  description?: string
  staff?: boolean
  /** Bettet die Liste als ersten Reiter in Datenbank-Ansichten ein (Verwaltung). */
  database?: (list: React.ReactNode) => React.ReactNode
}) {
  const list = (
    <ListView>
      <ListToolbar list="orders" />
      <DataTable
        columns={[
          "Auftrag",
          ...(staff ? ["Kunde"] : []),
          "Brutto",
          "Erteilt am",
          "Status",
          "",
        ]}
        numericColumns={[staff ? 2 : 1]}
        empty="Noch keine Aufträge."
        rows={page.items.map((order) => [
          <div key="order" className="max-w-lg min-w-36">
            {order.title && (
              <div className="font-medium wrap-anywhere whitespace-normal">
                {order.title}
              </div>
            )}
            <div
              className={
                order.title
                  ? "text-xs whitespace-nowrap text-muted-foreground tabular-nums"
                  : "font-medium whitespace-nowrap tabular-nums"
              }
            >
              {order.number}
            </div>
          </div>,
          ...(staff
            ? [
                <Link
                  key="customer"
                  href={`/customers/${order.customerId}`}
                  className={linkClass}
                >
                  {order.customer}
                </Link>,
              ]
            : []),
          formatCents(order.totals.grossCents),
          <span key="date" className="whitespace-nowrap tabular-nums">
            {formatBerlinDate(order.acceptedAt)}
          </span>,
          <OrderStatus key="status" order={order} />,
          staff ? (
            <RowDialogs key="actions">
              <OrderDetails order={order} staff={staff} />
              <OrderRowMenu
                id={order.id}
                number={order.number}
                active={order.status === "active"}
                projectId={order.projectId}
              />
            </RowDialogs>
          ) : (
            <OrderDetails key="actions" order={order} staff={staff} />
          ),
        ])}
      />
      <Pager total={page.total} />
    </ListView>
  )
  return (
    <>
      <PageHeader
        icon={ClipboardCheckIcon}
        title="Aufträge"
        description={description}
      />
      {database ? database(list) : list}
    </>
  )
}

function OrderStatus({ order }: { order: Order }) {
  const labels = {
    active: "Aktiv",
    completed: "Abgeschlossen",
    cancelled: "Storniert",
    withdrawn: "Widerrufen",
  }
  return (
    <Badge
      variant={
        order.status === "active" || order.status === "completed"
          ? "success"
          : "destructive"
      }
    >
      {labels[order.status]}
    </Badge>
  )
}

function OrderDetails({ order, staff }: { order: Order; staff?: boolean }) {
  return (
    <DetailsSheet
      name={order.number}
      description={order.title || "Auftragsdetails"}
    >
      <DetailFields
        title="Auftrag"
        fields={[
          ["Status", <OrderStatus key="status" order={order} />],
          ...(staff
            ? [
                [
                  "Kunde",
                  <Link
                    key="customer"
                    href={`/customers/${order.customerId}`}
                    className={linkClass}
                  >
                    {order.customer}
                  </Link>,
                ] as [string, React.ReactNode],
              ]
            : []),
          [
            "Angebot",
            <Link
              key="quote"
              href={`/quotes/${order.quoteId}`}
              className={linkClass}
            >
              {order.quote || "Angebot öffnen"}
            </Link>,
          ],
          ["Erteilt von", order.acceptedBy || "–"],
          ["Freigabe", order.approvedBy ?? "–"],
          [
            "Erteilt am",
            order.recordedManually
              ? formatBerlinDate(order.acceptedAt)
              : formatDateTime(order.acceptedAt),
          ],
        ]}
      />
      <DetailFields
        title="Beträge"
        fields={[
          ["Netto", formatCents(order.totals.netCents)],
          ["Brutto", formatCents(order.totals.grossCents)],
        ]}
      />
      {order.withdrawnAt && (
        <DetailFields
          title="Widerruf"
          fields={[
            ["Widerrufen am", formatDateTime(order.withdrawnAt)],
            ...(order.withdrawalReceiptCode
              ? [
                  [
                    "Bestätigung",
                    <Button
                      key="receipt"
                      variant="outline"
                      size="sm"
                      nativeButton={false}
                      render={
                        <a
                          href={`/orders/${order.id}/withdrawal/confirmation`}
                          download
                        />
                      }
                    >
                      <DownloadIcon aria-hidden /> {order.withdrawalReceiptCode}
                    </Button>,
                  ] as [string, React.ReactNode],
                ]
              : []),
          ]}
        />
      )}
      {!staff && order.withdrawable && (
        <WithdrawalDialog
          orderId={order.id}
          orderNumber={order.number}
          orderTitle={order.title}
        />
      )}
    </DetailsSheet>
  )
}
