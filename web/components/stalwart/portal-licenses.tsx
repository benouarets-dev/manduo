import {
  ChevronDownIcon,
  KeyRoundIcon,
  PlusIcon,
  ReceiptTextIcon,
  StoreIcon,
} from "lucide-react"
import Link from "next/link"
import { notFound } from "next/navigation"

import { DataTable } from "@/components/data-table"
import { HeaderBreadcrumbDetail } from "@/components/header-breadcrumb"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import { PageHeader } from "@/components/page-header"
import {
  LicenseActions,
  LicenseRefresh,
} from "@/components/stalwart/license-actions"
import { LicenseAssignmentTable } from "@/components/stalwart/license-assignment-table"
import {
  MailListCell,
  mailboxBillingCycles,
} from "@/components/stalwart/mailbox-cells"
import {
  MarketplaceAssignment,
  type AssignmentChoice,
} from "@/components/stalwart/marketplace-assignment"
import { PortalCsvExport } from "@/components/stalwart/portal-csv-export"
import { PortalMailboxCreate } from "@/components/stalwart/portal-mail-admin"
import { StorageOrders } from "@/components/stalwart/portal-mail-self-service"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLinkItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Progress } from "@/components/ui/progress"
import { TabLinks } from "@/components/ui/tabs"
import type {
  CustomerStalwartOverview,
  Schemas,
  StalwartMailbox,
} from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { listSearch, pageNumber, perPage, type Params } from "@/lib/paging"

type Subscription = CustomerStalwartOverview["subscriptions"][number]
type Storage = Schemas["PortalMailStorage"]

const invoicesHref = "/billing/invoices?origin=subscription"
const subscriptionsHref = "/billing/subscriptions"
const licenseStatuses = {
  active: "Aktiv",
  suspended: "Pausiert",
  cancelled: "Gekündigt",
}
const orderIssues = {
  payment: "Zahlung ausstehend",
  assigned: "Zuweisung ausstehend",
  applying: "Wird eingerichtet",
  revoking: "Wird freigegeben",
  rejected: "Abgelehnt",
} as const

function assignmentKind(sub: Subscription) {
  if (sub.service !== "E-Mail") return null
  if (sub.packageKind === "mailbox" || sub.packageKind === "storage_addon") {
    return sub.packageKind
  }
  return null
}

function licenseUnits(sub: Subscription) {
  return (
    sub.quantity * (assignmentKind(sub) === "mailbox" ? sub.mailboxCount : 1)
  )
}

function LicenseUsage({
  assigned,
  total,
}: {
  assigned: number
  total: number
}) {
  return (
    <div className="flex min-w-28 items-center gap-2 whitespace-nowrap tabular-nums">
      <div className="w-20">
        {total > 0 && (
          <Progress
            value={Math.min((100 * assigned) / total, 100)}
            className="w-full [&_[data-slot=progress-track]]:h-2"
            aria-label={`${assigned} von ${total} Lizenzen zugewiesen`}
          />
        )}
      </div>
      {assigned} / {total}
    </div>
  )
}

function groupByTariff<T extends { booking: Subscription }>(details: T[]) {
  const tariffs = new Map<string, T[]>()
  for (const entry of details) {
    const cycle = entry.booking.billingCycle
    const entries = tariffs.get(cycle)
    if (entries) entries.push(entry)
    else tariffs.set(cycle, [entry])
  }
  return tariffs
}

function tariffLabel(cycle: string) {
  return (
    mailboxBillingCycles[cycle as keyof typeof mailboxBillingCycles] ?? cycle
  )
}

function assignmentName(mailbox: StalwartMailbox) {
  return mailbox.displayName || mailbox.email
}

export function PortalLicenses({
  overview,
  market,
  storage,
  params,
  canViewInvoices,
  packageId,
}: {
  overview: CustomerStalwartOverview
  market: Storage
  storage: Storage
  params: Params
  canViewInvoices: boolean
  packageId?: string
}) {
  const byPackage = new Map<string, Subscription[]>()
  const familyByTariff = new Map<string, string>()
  for (const sub of overview.subscriptions) {
    const id = sub.packageFamilyId ?? sub.packageId
    familyByTariff.set(sub.packageId, id)
    const group = byPackage.get(id)
    if (group) group.push(sub)
    else byPackage.set(id, [sub])
  }
  for (const offer of market.offers) {
    familyByTariff.set(offer.id, offer.familyId ?? offer.id)
  }

  const bySubscription = new Map(
    [...storage.orders, ...market.orders].flatMap((order) =>
      order.subscriptionId ? [[order.subscriptionId, order] as const] : []
    )
  )
  const pendingRequests = storage.orders.filter(
    (order) => order.status === "requested"
  )
  const requestCount = new Map<string, number>()
  for (const { packageId: requested } of pendingRequests) {
    const id = familyByTariff.get(requested) ?? requested
    requestCount.set(id, (requestCount.get(id) ?? 0) + 1)
  }
  const mailboxesById = new Map(
    overview.mailboxes.map((mailbox) => [mailbox.id, mailbox])
  )
  const mailboxesBySubscription = new Map<string, StalwartMailbox[]>()
  for (const mailbox of overview.mailboxes) {
    const id = mailbox.package?.subscriptionId
    if (!id) continue
    const mailboxes = mailboxesBySubscription.get(id)
    if (mailboxes) mailboxes.push(mailbox)
    else mailboxesBySubscription.set(id, [mailbox])
  }
  const assignable = overview.mailboxLicenses?.assignableBySubscription ?? {}
  const freeForCreation = overview.mailboxLicenses?.bySubscription ?? {}
  const canCreateMailbox =
    overview.configured &&
    overview.domains.some((domain) => domain.status === "active")
  const marketIds = new Set(
    market.offers.map(({ id, familyId }) => familyId ?? id)
  )
  const marketOrderIds = new Set(market.orders.map(({ id }) => id))
  const search = listSearch(params).toLocaleLowerCase("de")
  const matchesSearch = (values: (string | undefined)[]) =>
    values.some((value) => value?.toLocaleLowerCase("de").includes(search))
  const offset = (pageNumber(params) - 1) * perPage

  function assignedMailboxes(sub: Subscription) {
    if (assignmentKind(sub) === "mailbox")
      return mailboxesBySubscription.get(sub.id) ?? []
    const order = bySubscription.get(sub.id)
    if (
      assignmentKind(sub) === "storage_addon" &&
      order?.mailboxId &&
      (order.status === "assigned" ||
        order.status === "applying" ||
        order.status === "active" ||
        order.status === "revoking")
    ) {
      const mailbox = mailboxesById.get(order.mailboxId)
      if (mailbox) return [mailbox]
    }
    return []
  }

  function quantities(bookings: Subscription[]) {
    const kind = assignmentKind(bookings[0])
    const purchased = bookings.filter(
      (booking) => booking.status !== "cancelled"
    )
    const total = purchased.reduce(
      (sum, booking) => sum + licenseUnits(booking),
      0
    )
    if (!kind) return { total, assigned: null, available: null }

    const assigned = purchased.reduce(
      (sum, booking) => sum + assignedMailboxes(booking).length,
      0
    )
    const available = purchased.reduce((sum, booking) => {
      if (booking.status !== "active") return sum
      if (kind === "mailbox") return sum + (assignable[booking.id] ?? 0)
      const order = bySubscription.get(booking.id)
      return (
        sum +
        Number(order?.status === "available" && marketOrderIds.has(order.id))
      )
    }, 0)
    return { total, assigned, available }
  }

  if (packageId) {
    const familyId = familyByTariff.get(packageId) ?? packageId
    const bookings = byPackage.get(familyId)
    if (!bookings?.length) notFound()
    const license = bookings[0]
    const kind = assignmentKind(license)
    const href = `/licenses/${encodeURIComponent(packageId)}`
    const showIssues = params.tab === "problems"
    const details = bookings.map((booking) => {
      const order = bySubscription.get(booking.id)
      const issue = order
        ? orderIssues[order.status as keyof typeof orderIssues]
        : undefined
      const status = issue ?? licenseStatuses[booking.status]
      return {
        booking,
        order,
        mailboxes: assignedMailboxes(booking),
        status,
        issue: Boolean(issue) || booking.status === "suspended",
      }
    })
    const issues = details.filter(({ issue }) => issue)
    const matches = details.flatMap((detail) => {
      if (
        matchesSearch([tariffLabel(detail.booking.billingCycle), detail.status])
      )
        return [detail]
      const mailboxes = detail.mailboxes.filter((mailbox) =>
        matchesSearch([mailbox.email, assignmentName(mailbox)])
      )
      return mailboxes.length ? [{ ...detail, mailboxes }] : []
    })
    const tariffDetails = groupByTariff(details)
    const visibleTariffs = groupByTariff(matches)
    const choices: AssignmentChoice[] = []
    for (const [cycle, entries] of tariffDetails) {
      // The purchased seats in a tariff are interchangeable. Keep using the actual booking for fulfillment.
      const oldestFirst = [...entries].reverse()
      if (kind === "mailbox") {
        const free = oldestFirst.find(
          ({ booking }) =>
            booking.status === "active" && (assignable[booking.id] ?? 0) > 0
        )
        if (free)
          choices.push({ id: free.booking.id, label: tariffLabel(cycle), kind })
      } else if (kind === "storage_addon") {
        const free = oldestFirst.find(
          ({ booking, order }) =>
            booking.status === "active" &&
            order?.status === "available" &&
            marketOrderIds.has(order.id)
        )
        if (free?.order)
          choices.push({ id: free.order.id, label: tariffLabel(cycle), kind })
      }
    }
    const eligibleMailboxes = overview.mailboxes
      .filter((mailbox) =>
        kind === "mailbox"
          ? !mailbox.package &&
            (mailbox.status === "active" || Boolean(mailbox.exportUntil))
          : mailbox.status === "active" &&
            (mailbox.quotaMb > 0 || mailbox.package?.status === "active")
      )
      .map(({ id, email }) => ({ id, email }))

    return (
      <section className="space-y-6">
        <HeaderBreadcrumbDetail href={href} label={license.packageName} />
        <PageHeader
          icon={KeyRoundIcon}
          title={license.packageName}
          titleBadge={<Badge variant="outline">{license.service}</Badge>}
        >
          <ButtonGroup aria-label="Lizenzaktionen">
            {kind && (
              <MarketplaceAssignment
                choices={choices}
                packageName={license.packageName}
                mailboxes={eligibleMailboxes}
              />
            )}
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button
                    type="button"
                    variant={kind ? "default" : "outline"}
                    size={kind ? "icon" : "default"}
                    className={
                      kind
                        ? "w-8 border-l! border-primary-foreground/20"
                        : undefined
                    }
                    aria-label={kind ? "Weitere Lizenzaktionen" : undefined}
                  />
                }
              >
                {!kind && "Lizenzaktionen"}
                <ChevronDownIcon aria-hidden />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-56">
                {marketIds.has(familyId) && (
                  <DropdownMenuLinkItem
                    render={
                      <Link
                        href={`/marketplace?q=${encodeURIComponent(license.packageName)}`}
                      />
                    }
                  >
                    <PlusIcon aria-hidden /> Weitere buchen
                  </DropdownMenuLinkItem>
                )}
                <LicenseRefresh inMenu />
                {!showIssues && (
                  <PortalCsvExport
                    inMenu
                    filename="lizenzzuweisungen.csv"
                    columns={[
                      "Buchungsdatum",
                      "Anzahl",
                      "Name",
                      "E-Mail-Adresse",
                      "Status",
                    ]}
                    rows={matches.flatMap(({ booking, mailboxes, status }) => {
                      const date = formatDate(booking.createdAt)
                      return mailboxes.length
                        ? mailboxes.map((mailbox) => [
                            date,
                            licenseUnits(booking),
                            assignmentName(mailbox),
                            mailbox.email,
                            status,
                          ])
                        : [[date, licenseUnits(booking), "", "", status]]
                    })}
                  />
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </ButtonGroup>
        </PageHeader>
        <TabLinks
          label="Produktansicht"
          items={[
            { href, label: "Zuweisungen", active: !showIssues },
            {
              href: `${href}?tab=problems`,
              label: `Fehler & Probleme (${issues.length})`,
              active: showIssues,
            },
          ]}
        />
        {showIssues ? (
          <DataTable
            columns={["Buchung", "Status", ""]}
            empty="Für dieses Produkt liegen keine offenen Probleme vor."
            rows={issues.map(({ booking, order, status }) => [
              formatDate(booking.createdAt),
              <Badge key="status" variant="warning">
                {status}
              </Badge>,
              canViewInvoices &&
              order?.status === "payment" &&
              order.invoiceId ? (
                <Button
                  key="invoices"
                  variant="outline"
                  size="sm"
                  nativeButton={false}
                  render={<Link href={invoicesHref} />}
                >
                  Rechnungen öffnen
                </Button>
              ) : null,
            ])}
          />
        ) : (
          <ListView aria-label="Buchungen und Zuweisungen">
            <ListToolbar list="portalLicenseAssignments" />
            <LicenseAssignmentTable
              groups={[...visibleTariffs]
                .slice(offset, offset + perPage)
                .map(([cycle, matching]) => {
                  const entries = tariffDetails.get(cycle) ?? matching
                  const first = entries[0]
                  const { total, assigned } = quantities(
                    entries.map(({ booking }) => booking)
                  )
                  const mailboxes = [
                    ...new Map(
                      matching.flatMap(({ mailboxes }) =>
                        mailboxes.map(
                          (mailbox) => [mailbox.id, mailbox] as const
                        )
                      )
                    ).values(),
                  ].sort((a, b) =>
                    assignmentName(a).localeCompare(assignmentName(b), "de")
                  )
                  const status = entries.every(
                    (entry) => entry.status === first.status
                  )
                    ? first.status
                    : "Gemischt"
                  const displayName = tariffLabel(cycle)
                  const createBooking = entries.find(
                    ({ booking }) => (freeForCreation[booking.id] ?? 0) > 0
                  )?.booking
                  const onlyBooking =
                    entries.length === 1 ? first.booking : undefined
                  return {
                    id: cycle,
                    label: displayName,
                    booking: [
                      <span key="tariff" className="font-medium">
                        {displayName}
                      </span>,
                      assigned !== null ? (
                        <LicenseUsage
                          key="usage"
                          assigned={assigned}
                          total={total}
                        />
                      ) : (
                        "–"
                      ),
                      null,
                      <Badge
                        key="status"
                        variant={
                          status === licenseStatuses.active
                            ? "success"
                            : "secondary"
                        }
                      >
                        {status}
                      </Badge>,
                      <div key="actions" className="flex items-center gap-1">
                        {kind === "mailbox" &&
                          canCreateMailbox &&
                          createBooking && (
                            <PortalMailboxCreate
                              domains={overview.domains}
                              available={freeForCreation[createBooking.id]}
                              subscriptionId={createBooking.id}
                            />
                          )}
                        <LicenseActions
                          name={`${license.packageName} · ${displayName}`}
                          invoicesHref={
                            canViewInvoices &&
                            entries.some(({ order }) => order?.invoiceId)
                              ? invoicesHref
                              : undefined
                          }
                          cancellationId={
                            onlyBooking?.status !== "cancelled"
                              ? onlyBooking?.id
                              : undefined
                          }
                          marketHref={
                            marketIds.has(familyId)
                              ? `/marketplace?q=${encodeURIComponent(license.packageName)}`
                              : undefined
                          }
                          billingHref={subscriptionsHref}
                        />
                      </div>,
                    ],
                    mailboxes: mailboxes.map((mailbox) => ({
                      id: `${cycle}:${mailbox.id}`,
                      cells: [
                        <div
                          key="mailbox"
                          className="flex h-10 items-center pl-9 font-medium whitespace-nowrap"
                        >
                          {assignmentName(mailbox)}
                        </div>,
                        null,
                        <span key="email" className="whitespace-nowrap">
                          {mailbox.email}
                        </span>,
                        <Badge
                          key="status"
                          variant={
                            mailbox.status === "active"
                              ? "success"
                              : "secondary"
                          }
                        >
                          {mailbox.status === "active" ? "Aktiv" : "Pausiert"}
                        </Badge>,
                        <LicenseActions
                          key="actions"
                          name={mailbox.email}
                          mailbox={{
                            id: mailbox.id,
                            email: mailbox.email,
                            canRevoke:
                              kind === "mailbox" && mailbox.status === "active",
                          }}
                        />,
                      ],
                    })),
                  }
                })}
            />
            <Pager total={visibleTariffs.size} />
          </ListView>
        )}
      </section>
    )
  }

  const groups = [...byPackage.values()].map((bookings) => ({
    license: bookings[0],
    bookings,
    ...quantities(bookings),
    requests:
      requestCount.get(bookings[0].packageFamilyId ?? bookings[0].packageId) ??
      0,
  }))
  const services = [
    ...new Set(groups.map(({ license }) => license.service)),
  ].sort((a, b) => a.localeCompare(b, "de"))
  const products = groups
    .filter(
      ({ license, bookings, available, assigned }) =>
        (!params.service || params.service === license.service) &&
        (params.belegung !== "available" || (available ?? 0) > 0) &&
        (params.belegung !== "assigned" || (assigned ?? 0) > 0) &&
        (!params.status ||
          bookings.some(({ status }) => status === params.status)) &&
        matchesSearch([
          license.packageName,
          license.service,
          license.articleName,
          license.articleNumber,
          ...bookings.flatMap((booking) =>
            assignedMailboxes(booking).flatMap((mailbox) => [
              mailbox.email,
              assignmentName(mailbox),
            ])
          ),
        ])
    )
    .sort((a, b) =>
      a.license.packageName.localeCompare(b.license.packageName, "de")
    )
  const showRequests = params.tab === "requests"

  return (
    <div className="space-y-6">
      <PageHeader title="Lizenzen" icon={KeyRoundIcon}>
        <LicenseRefresh />
        <ButtonGroup aria-label="Lizenzaktionen">
          <Button nativeButton={false} render={<Link href="/marketplace" />}>
            <StoreIcon aria-hidden /> Zum Marktplatz
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  type="button"
                  size="icon"
                  aria-label="Weitere Lizenzaktionen"
                  className="w-8 border-l! border-primary-foreground/20"
                />
              }
            >
              <ChevronDownIcon aria-hidden />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-56">
              <DropdownMenuLinkItem render={<Link href={subscriptionsHref} />}>
                <ReceiptTextIcon aria-hidden /> Gebuchte Produkte
              </DropdownMenuLinkItem>
              {!showRequests && (
                <PortalCsvExport
                  inMenu
                  filename="lizenzen.csv"
                  columns={[
                    "Produkt",
                    "Dienst",
                    "Gebucht",
                    "Zugewiesen",
                    "Verfügbar",
                    "Offene Anfragen",
                  ]}
                  rows={products.map(
                    ({ license, total, assigned, available, requests }) => [
                      license.packageName,
                      license.service,
                      total,
                      assigned ?? "",
                      available ?? "",
                      requests,
                    ]
                  )}
                />
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </ButtonGroup>
      </PageHeader>
      <section className="space-y-4">
        <TabLinks
          label="Lizenzansicht"
          items={[
            { href: "/licenses", label: "Lizenzen", active: !showRequests },
            {
              href: "/licenses?tab=requests",
              label: `Lizenzanfragen (${pendingRequests.length})`,
              active: showRequests,
            },
          ]}
        />
        {showRequests ? (
          pendingRequests.length ? (
            <StorageOrders
              storage={{ ...storage, orders: pendingRequests }}
              canSeeBilling={canViewInvoices}
            />
          ) : (
            <DataTable
              columns={["Produkt", "Postfach"]}
              rows={[]}
              empty="Keine offenen Lizenzanfragen."
            />
          )
        ) : (
          <>
            <p className="text-sm text-muted-foreground">
              {products.length} {products.length === 1 ? "Produkt" : "Produkte"}
            </p>
            <ListView>
              <ListToolbar
                list="portalLicenses"
                extraFilters={[
                  {
                    name: "service",
                    label: "Dienst",
                    options: services.map((service) => [service, service]),
                  },
                  {
                    name: "status",
                    label: "Buchungsstatus",
                    options: Object.entries(licenseStatuses),
                  },
                  {
                    name: "belegung",
                    label: "Belegung",
                    options: [
                      ["available", "Freie Lizenzen"],
                      ["assigned", "Zugewiesene Lizenzen"],
                    ],
                  },
                ]}
              />
              <DataTable
                columns={["Produkt", "Dienst", "Zugewiesen", ""]}
                empty={
                  byPackage.size
                    ? "Keine passenden Lizenzen gefunden."
                    : "Noch keine Lizenzen gebucht."
                }
                rows={products
                  .slice(offset, offset + perPage)
                  .map(({ license, assigned, total }) => {
                    const id = license.packageFamilyId ?? license.packageId
                    const href = `/licenses/${encodeURIComponent(id)}`
                    return [
                      <MailListCell
                        key="name"
                        primary={
                          <Link
                            href={href}
                            className="text-primary hover:underline"
                          >
                            {license.packageName}
                          </Link>
                        }
                        secondary={license.articleNumber}
                      />,
                      <Badge variant="outline" key="service">
                        {license.service}
                      </Badge>,
                      assigned === null ? (
                        "–"
                      ) : (
                        <LicenseUsage
                          key="usage"
                          assigned={assigned}
                          total={total}
                        />
                      ),
                      <LicenseActions
                        key="actions"
                        name={license.packageName}
                        licensesHref={href}
                        marketHref={
                          marketIds.has(id)
                            ? `/marketplace?q=${encodeURIComponent(license.packageName)}`
                            : undefined
                        }
                      />,
                    ]
                  })}
              />
              <Pager total={products.length} />
            </ListView>
          </>
        )}
      </section>
    </div>
  )
}
