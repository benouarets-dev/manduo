import {
  ChevronDownIcon,
  PackageIcon,
  ReceiptTextIcon,
  StoreIcon,
} from "lucide-react"
import Link from "next/link"

import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  LicenseActions,
  LicenseRefresh,
} from "@/components/stalwart/license-actions"
import {
  MailDetailFields,
  MailDetailsSheet,
} from "@/components/stalwart/mail-details-sheet"
import {
  formatMB,
  mailboxBillingCycles,
  MailListCell,
} from "@/components/stalwart/mailbox-cells"
import { PortalCsvExport } from "@/components/stalwart/portal-csv-export"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { CustomerStalwartOverview, Schemas } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"
import { listSearch, pageNumber, perPage, type Params } from "@/lib/paging"

const invoicesHref = "/billing/invoices?origin=subscription"

const statusLabels = {
  active: "Aktiv",
  payment: "Zahlung ausstehend",
  suspended: "Pausiert",
  cancelled: "Gekündigt",
}

export function PortalSubscriptions({
  overview,
  marketplace,
  params,
  canViewInvoices,
  canCancel,
  allowSEPA,
}: {
  overview: CustomerStalwartOverview
  marketplace?: Schemas["PortalMailStorage"]
  params: Params
  canViewInvoices: boolean
  canCancel: boolean
  allowSEPA: boolean
}) {
  const query = listSearch(params).toLowerCase()
  const services = [
    ...new Set(overview.subscriptions.map(({ service }) => service)),
  ].sort((a, b) => a.localeCompare(b, "de"))
  const assignments = new Map<
    string,
    {
      email: string
      plan: NonNullable<
        CustomerStalwartOverview["mailboxes"][number]["package"]
      >
    }[]
  >()
  for (const { email, package: plan } of overview.mailboxes) {
    if (!plan) continue
    const current = assignments.get(plan.subscriptionId) ?? []
    current.push({ email, plan })
    assignments.set(plan.subscriptionId, current)
  }
  const cycles = [
    ...new Set(overview.subscriptions.map(({ billingCycle }) => billingCycle)),
  ]
  const marketIds = new Set(marketplace?.offers.map(({ id }) => id))
  const awaitingPayment = new Set(
    marketplace?.orders
      .filter(({ status }) => status === "payment")
      .map(({ subscriptionId }) => subscriptionId)
  )
  const items = overview.subscriptions
    .map((item) => ({
      ...item,
      displayStatus:
        item.status !== "cancelled" && awaitingPayment.has(item.id)
          ? ("payment" as const)
          : item.status,
    }))
    .filter(
      (item) =>
        (!params.service || params.service === item.service) &&
        (!params.status || params.status === item.displayStatus) &&
        (!params.cycle || params.cycle === item.billingCycle) &&
        [
          item.packageName,
          item.service,
          item.articleNumber,
          item.articleName,
          ...(assignments.get(item.id) ?? []).map(({ email }) => email),
        ].some((value) => value?.toLowerCase().includes(query))
    )
  const offset = (pageNumber(params) - 1) * perPage
  const payment = allowSEPA
    ? "Online-Zahlung oder SEPA-Überweisung"
    : "Online-Zahlung"
  const csvExport = (
    <PortalCsvExport
      variant="default"
      inMenu={canViewInvoices}
      filename="gebuchte-pakete.csv"
      columns={[
        "Produkt",
        "Dienst",
        "Rhythmus",
        "Menge",
        "Status",
        "Gebucht am",
      ]}
      rows={items.map((item) => [
        item.packageName,
        item.service,
        mailboxBillingCycles[
          item.billingCycle as keyof typeof mailboxBillingCycles
        ] ?? "",
        item.quantity,
        statusLabels[item.displayStatus],
        formatDateTime(item.createdAt),
      ])}
    />
  )

  return (
    <>
      <PageHeader icon={PackageIcon} title="Abonnements">
        {canViewInvoices ? (
          <ButtonGroup aria-label="Abonnementaktionen">
            <Button
              nativeButton={false}
              className="px-2.5"
              render={<Link href={invoicesHref} />}
            >
              <ReceiptTextIcon aria-hidden />
              Abonnementrechnungen
            </Button>
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button
                    type="button"
                    size="icon"
                    aria-label="Weitere Abonnementaktionen"
                    className="w-8 border-l! border-primary-foreground/20"
                  />
                }
              >
                <ChevronDownIcon aria-hidden />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="min-w-48">
                {csvExport}
              </DropdownMenuContent>
            </DropdownMenu>
          </ButtonGroup>
        ) : (
          csvExport
        )}
      </PageHeader>
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold">Gebuchte Pakete</h2>
            <p className="text-xs text-muted-foreground">
              {items.length} {items.length === 1 ? "Buchung" : "Buchungen"}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <LicenseRefresh />
            {canCancel && (
              <Button
                variant="outline"
                nativeButton={false}
                render={<Link href="/marketplace" />}
              >
                <StoreIcon aria-hidden /> Weitere Produkte buchen
              </Button>
            )}
          </div>
        </div>
        <ListView>
        <ListToolbar
          list="customerSubscriptions"
          extraFilters={[
            {
              name: "status",
              label: "Status",
              options: Object.entries(statusLabels).filter(
                ([value]) => value !== "payment" || Boolean(marketplace)
              ),
            },
            {
              name: "service",
              label: "Dienst",
              options: services.map((service) => [service, service]),
            },
            {
              name: "cycle",
              label: "Rhythmus",
              options: cycles.map((cycle) => [
                cycle,
                mailboxBillingCycles[
                  cycle as keyof typeof mailboxBillingCycles
                ] ?? cycle,
              ]),
            },
          ]}
        />
        <DataTable
          columns={[
            "Paket",
            "Dienst",
            "Rhythmus",
            "Menge",
            "Zahlungsart",
            "Status",
            "Nächste Zahlung",
            "",
          ]}
          empty={
            overview.subscriptions.length
              ? "Keine passenden Paketbuchungen."
              : "Noch keine Pakete gebucht."
          }
          rows={items.slice(offset, offset + perPage).map((item) => {
            const links = assignments.get(item.id) ?? []
            const cycle =
              mailboxBillingCycles[
                item.billingCycle as keyof typeof mailboxBillingCycles
              ] ?? "–"
            const licenseHref = `/licenses/${encodeURIComponent(item.packageFamilyId ?? item.packageId)}`
            const marketHref = marketIds.has(item.packageId)
              ? `/marketplace?q=${encodeURIComponent(item.packageName)}`
              : undefined
            const nextPayment =
              canViewInvoices && item.displayStatus === "active"
                ? (item.nextPaymentOn ??
                  links
                    .flatMap(({ plan }) =>
                      plan.nextPaymentOn ? [plan.nextPaymentOn] : []
                    )
                    .sort()[0])
                : undefined
            return [
              <MailListCell
                key="name"
                primary={
                  canCancel ? (
                    <Link
                      href={licenseHref}
                      className="text-primary hover:underline"
                    >
                      {item.packageName}
                    </Link>
                  ) : (
                    item.packageName
                  )
                }
                secondary={[item.articleNumber, item.articleName]
                  .filter(Boolean)
                  .join(" · ")}
              />,
              <Badge key="service" variant="outline">
                {item.service}
              </Badge>,
              cycle,
              `${item.quantity}×`,
              payment,
              <Badge
                key="status"
                variant={
                  item.displayStatus === "active"
                    ? "success"
                    : item.displayStatus === "payment"
                      ? "warning"
                      : "secondary"
                }
              >
                {statusLabels[item.displayStatus]}
              </Badge>,
              nextPayment ? formatDate(nextPayment) : "–",
              <div key={item.id} className="flex items-center gap-1">
                <MailDetailsSheet
                  name={item.packageName}
                  description="Paketbuchung"
                >
                  <MailDetailFields
                    title="Buchung"
                    fields={[
                      ["Dienst", item.service],
                      ["Rhythmus", cycle],
                      ["Zahlungsart", payment],
                      ["Status", statusLabels[item.displayStatus]],
                      ["Seit", formatDateTime(item.createdAt)],
                      ...(item.cancelledAt
                        ? [
                            [
                              "Gekündigt am",
                              formatDateTime(item.cancelledAt),
                            ] as [string, string],
                          ]
                        : []),
                      ...(item.service === "E-Mail"
                        ? [
                            [
                              "Postfächer",
                              item.quantity * item.mailboxCount,
                            ] as [string, number],
                            [
                              "Speicherkontingent",
                              formatMB(item.quantity * item.quotaMb),
                            ] as [string, string],
                          ]
                        : []),
                    ]}
                  />
                  {links.map(({ email, plan }) => (
                    <MailDetailFields
                      key={email}
                      title={email}
                      fields={[
                        ["Beginn", formatDate(plan.startsOn)],
                        [
                          "Ende",
                          plan.endsOn ? formatDate(plan.endsOn) : "Unbefristet",
                        ],
                        [
                          "Nächste Zahlung",
                          item.status !== "cancelled" && plan.nextPaymentOn
                            ? formatDate(plan.nextPaymentOn)
                            : "–",
                        ],
                      ]}
                    />
                  ))}
                </MailDetailsSheet>
                {(canCancel || canViewInvoices) && (
                  <LicenseActions
                    name={item.packageName}
                    licensesHref={canCancel ? licenseHref : undefined}
                    invoicesHref={canViewInvoices ? invoicesHref : undefined}
                    showPaymentSettings={canViewInvoices}
                    marketHref={marketHref}
                    cancellationId={
                      canCancel && item.status !== "cancelled"
                        ? item.id
                        : undefined
                    }
                  />
                )}
              </div>,
            ]
          })}
        />
        <Pager total={items.length} />
        </ListView>
      </section>
    </>
  )
}
