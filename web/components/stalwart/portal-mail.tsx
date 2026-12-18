import { NewTabHint } from "@/components/new-tab-hint"
import {
  ExternalLinkIcon,
  GlobeIcon,
  HardDriveIcon,
  MailIcon,
  PackageIcon,
  StoreIcon,
} from "lucide-react"
import Link from "next/link"

import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { MetricCard } from "@/components/overview"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  DomainDetails,
  MailStorageSummary,
  MailboxStorageSummary,
} from "@/components/stalwart/mail-directory-details"
import { MailServerSettings } from "@/components/stalwart/mail-server-settings"
import {
  formatMB,
  MailListCell,
  MailStatus,
} from "@/components/stalwart/mailbox-cells"
import { StorageOrders } from "@/components/stalwart/portal-mail-self-service"
import { PortalMailboxCreate } from "@/components/stalwart/portal-mail-admin"
import { PortalMailboxMenu } from "@/components/stalwart/portal-mailbox-menu"
import { StorageCart } from "@/components/stalwart/portal-mail-storage-cart"
import { Button } from "@/components/ui/button"
import type { CustomerStalwartOverview, Schemas } from "@/lib/api"
import { listSearch, pageNumber, perPage, type Params } from "@/lib/paging"

export const portalMailPages = {
  overview: { title: "E-Mail", icon: MailIcon },
  mailboxes: { title: "Postfächer", icon: MailIcon },
  domains: { title: "Domains", icon: GlobeIcon },
} as const

type View = keyof typeof portalMailPages

export function PortalMail({
  overview,
  view,
  params,
  storage,
  marketplace,
  admin,
  canSeeBilling = false,
}: {
  overview: CustomerStalwartOverview
  storage?: Schemas["PortalMailStorage"]
  marketplace?: Schemas["PortalMailStorage"]
  admin: boolean
  canSeeBilling?: boolean
  view: View
  params: Params
}) {
  const page = portalMailPages[view]

  return (
    <div className="space-y-6">
      <PageHeader title={page.title} icon={page.icon}>
        {overview.webmailUrl &&
          (view === "overview" || view === "mailboxes") && (
            <Button
              variant="outline"
              nativeButton={false}
              render={
                <a
                  href={overview.webmailUrl}
                  target="_blank"
                  rel="noreferrer"
                />
              }
            >
              <ExternalLinkIcon aria-hidden />
              <NewTabHint />
              Webmail öffnen
            </Button>
          )}
        {admin && (view === "overview" || view === "mailboxes") && (
          <Button
            variant="outline"
            nativeButton={false}
            render={<Link href="/marketplace" />}
          >
            <StoreIcon aria-hidden /> Marktplatz
          </Button>
        )}
        {view === "mailboxes" &&
          storage &&
          !admin &&
          overview.mailboxes.length > 0 && (
            <StorageCart mailboxes={overview.mailboxes} storage={storage} />
          )}
        {view === "mailboxes" && admin && overview.configured && (
          <PortalMailboxCreate
            domains={overview.domains}
            available={overview.mailboxLicenses?.available ?? 0}
          />
        )}
      </PageHeader>
      {view === "overview" && (
        <MailOverview overview={overview} admin={admin} />
      )}
      {view === "mailboxes" && (
        <>
          <MailboxList
            overview={overview}
            params={params}
            storage={storage}
            marketplace={marketplace}
            admin={admin}
          />
          {storage && (
            <StorageOrders storage={storage} canSeeBilling={canSeeBilling} />
          )}
        </>
      )}
      {view === "domains" && <DomainList overview={overview} params={params} />}
    </div>
  )
}

function MailOverview({
  overview,
  admin,
}: {
  overview: CustomerStalwartOverview
  admin: boolean
}) {
  return (
    <>
      <div className="grid auto-rows-fr gap-px overflow-hidden rounded-xl border bg-card *:rounded-none *:border-0 *:shadow-[1px_0_0_0_var(--color-border),0_1px_0_0_var(--color-border)] sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          href="/email/mailboxes"
          icon={MailIcon}
          label="Postfächer"
          value={overview.mailboxes.length}
          description={`${overview.usedMailboxes} aktiv`}
        />
        <MetricCard
          href="/email/domains"
          icon={GlobeIcon}
          label="Domains"
          value={overview.domains.length}
          description="Diesem Konto zugeordnet"
        />
        <MetricCard
          icon={HardDriveIcon}
          label="Belegter Speicher"
          value={formatMB(overview.usedStorageMb)}
          description={
            overview.allocatedStorageMb > 0
              ? `${formatMB(overview.allocatedStorageMb)} gemeldete Speicherlimits`
              : "Kein Speicherlimit gemeldet"
          }
        />
        {admin && (
          <MetricCard
            href="/licenses"
            icon={PackageIcon}
            label="Aktive E-Mail-Paketbuchungen"
            value={
              overview.subscriptions.filter(
                (item) => item.status === "active" && item.service === "E-Mail"
              ).length
            }
            description="Kontingente und Laufzeiten"
          />
        )}
      </div>
      <MailServerSettings
        imapHost={overview.imapHost}
        smtpHost={overview.smtpHost}
      />
    </>
  )
}

function matches(query: string, values: (string | undefined)[]) {
  return values.some((value) => value?.toLowerCase().includes(query))
}

function MailboxList({
  overview,
  params,
  storage,
  marketplace,
  admin,
}: {
  overview: CustomerStalwartOverview
  params: Params
  storage?: Schemas["PortalMailStorage"]
  marketplace?: Schemas["PortalMailStorage"]
  admin: boolean
}) {
  const query = listSearch(params).toLowerCase()
  const { status, domain } = params
  const domainFilter = typeof domain === "string" ? domain : undefined
  const domains = [
    ...new Set([
      ...overview.domains.map(({ name }) => name),
      ...overview.mailboxes.flatMap((mailbox) =>
        mailbox.domain ? [mailbox.domain] : []
      ),
    ]),
  ].sort((a, b) => a.localeCompare(b))
  const items = overview.mailboxes.filter(
    (mailbox) =>
      (!status || status === mailbox.status) &&
      (!domainFilter || domainFilter === mailbox.domain) &&
      matches(query, [mailbox.email, mailbox.displayName, ...mailbox.aliases])
  )
  const offset = (pageNumber(params) - 1) * perPage
  const emailSubscriptions = new Set(
    overview.subscriptions
      .filter((sub) => sub.service === "E-Mail" && sub.status === "active")
      .map((sub) => sub.id)
  )
  const availableAddons = (marketplace?.orders ?? [])
    .filter(
      (order) =>
        order.packageKind === "storage_addon" &&
        order.status === "available" &&
        order.subscriptionId &&
        emailSubscriptions.has(order.subscriptionId)
    )
    .map((order) => ({ id: order.id, name: order.packageName }))
  const availableLicenses = overview.subscriptions
    .filter(
      (sub) =>
        (overview.mailboxLicenses?.assignableBySubscription[sub.id] ?? 0) > 0
    )
    .map((sub) => ({ id: sub.id, name: sub.packageName }))

  return (
    <ListView aria-label="Postfachliste">
      <ListToolbar
        list="customerMailboxes"
        extraFilters={
          domains.length
            ? [
                {
                  name: "domain",
                  label: "Domain",
                  options: domains.map((name) => [name, name]),
                },
              ]
            : []
        }
      />
      <DataTable
        columns={["Postfach", "Speicher", "Paket", "Status", ""]}
        empty={
          overview.mailboxes.length
            ? "Keine passenden Postfächer."
            : admin
              ? "Noch keine Postfächer eingerichtet."
              : "Deiner bestätigten E-Mail-Adresse ist kein Postfach zugeordnet."
        }
        rows={items.slice(offset, offset + perPage).map((mailbox) => [
          <MailListCell
            key="name"
            primary={mailbox.email}
            secondary={
              mailbox.displayName !== mailbox.email
                ? mailbox.displayName
                : undefined
            }
          />,
          <MailboxStorageSummary key="storage" mailbox={mailbox} />,
          mailbox.package?.name || "–",
          <MailStatus key="status" status={mailbox.status} />,
          <div key="details" className="flex justify-end">
            <PortalMailboxMenu
              mailbox={mailbox}
              canManage={admin && overview.configured}
              imapHost={overview.imapHost}
              smtpHost={overview.smtpHost}
              licenses={
                admin
                  ? availableLicenses.filter(
                      ({ id }) => id !== mailbox.package?.subscriptionId
                    )
                  : []
              }
              addons={admin ? availableAddons : []}
              storage={!admin && mailbox.selfService ? storage : undefined}
            />
          </div>,
        ])}
      />
      <Pager total={items.length} />
    </ListView>
  )
}

function DomainList({
  overview,
  params,
}: {
  overview: CustomerStalwartOverview
  params: Params
}) {
  const query = listSearch(params).toLowerCase()
  const items = overview.domains.filter(
    (domain) =>
      (!params.status || params.status === domain.status) &&
      matches(query, [domain.name, domain.description])
  )
  const offset = (pageNumber(params) - 1) * perPage

  return (
    <ListView aria-label="Domainliste">
      <ListToolbar list="customerMailDomains" />
      <DataTable
        columns={["Domain", "Postfächer", "Speicher", "Status", ""]}
        empty={
          overview.domains.length
            ? "Keine passenden Domains."
            : "Noch keine Domains zugeordnet."
        }
        rows={items.slice(offset, offset + perPage).map((domain) => {
          const count = (
            <Link
              href={`/email/mailboxes?domain=${encodeURIComponent(domain.name)}`}
              className="text-link hover:underline"
              aria-label={`Postfächer für ${domain.name} anzeigen`}
            >
              {domain.mailboxCount}
            </Link>
          )
          return [
            <MailListCell key="name" primary={domain.name} />,
            <span key="count">{count}</span>,
            <MailStorageSummary
              key="storage"
              used={domain.usedStorageMb}
              quota={domain.quotaStorageMb}
            />,
            <MailStatus key="status" status={domain.status} />,
            <DomainDetails
              key="details"
              domain={domain}
              mailboxCount={count}
            />,
          ]
        })}
      />
      <Pager total={items.length} />
    </ListView>
  )
}
