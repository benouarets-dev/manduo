import type { ReactNode } from "react"

import type { MailRowDialogControls } from "@/components/stalwart/mail-row-actions"

import {
  MailDetailFields,
  MailDetailsSheet,
} from "@/components/stalwart/mail-details-sheet"
import {
  formatMB,
  MailboxContract,
  MailStatus,
  UsageBar,
} from "@/components/stalwart/mailbox-cells"
import type {
  StalwartDomain,
  StalwartMailbox,
  StalwartTenantDirectory,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

export function MailStorageSummary({
  used,
  quota,
}: {
  used: number
  quota: number
}) {
  return (
    <span className="text-xs whitespace-nowrap tabular-nums">
      {formatMB(used)}
      <span className="text-muted-foreground">
        {quota > 0 ? ` / ${formatMB(quota)}` : " belegt"}
      </span>
    </span>
  )
}

function mailboxStorageLimit(mailbox: StalwartMailbox) {
  // Ohne Kunde gibt es kein Paket und damit auch kein Limit (System-Postfächer).
  if (!mailbox.customerId) return { quota: 0, fromLicense: false }
  const quota = mailbox.quotaMb || mailbox.package?.licensedQuotaMb || 0
  return { quota, fromLicense: mailbox.quotaMb === 0 && quota > 0 }
}

export function MailboxStorageSummary({
  mailbox,
}: {
  mailbox: StalwartMailbox
}) {
  const { quota, fromLicense } = mailboxStorageLimit(mailbox)
  if (quota === 0) {
    return (
      <div className="w-28 space-y-1">
        <span className="block text-xs whitespace-nowrap tabular-nums">
          {formatMB(mailbox.usedMb)}
        </span>
        <p className="text-xs text-muted-foreground">Kein Limit</p>
      </div>
    )
  }
  return (
    <div
      className="w-28 space-y-1"
      title={fromLicense ? "Speicherlimit laut Lizenz" : undefined}
    >
      <MailStorageSummary used={mailbox.usedMb} quota={quota} />
      {fromLicense && (
        <span className="sr-only">Speicherlimit laut Lizenz</span>
      )}
      <UsageBar used={mailbox.usedMb} total={quota} />
    </div>
  )
}

function StorageDetails({
  used,
  quota,
  fromLicense,
}: {
  used: number
  quota: number
  fromLicense?: boolean
}) {
  return (
    <MailDetailFields
      title="Speicher"
      fields={[
        ["Belegt", formatMB(used)],
        [
          fromLicense ? "Limit laut Lizenz" : "Limit",
          quota > 0 ? formatMB(quota) : "Kein Limit gemeldet",
        ],
      ]}
    />
  )
}

function DirectoryTimestamps({
  createdAt,
  lastSyncedAt,
}: Pick<StalwartMailbox, "createdAt" | "lastSyncedAt">) {
  return (
    <MailDetailFields
      title="Zeitpunkte"
      fields={[
        ["Angelegt am", formatDateTime(createdAt)],
        [
          "Zuletzt synchronisiert",
          lastSyncedAt
            ? formatDateTime(lastSyncedAt)
            : "Noch nicht synchronisiert",
        ],
      ]}
    />
  )
}

export function MailboxDetails({
  mailbox,
  customer,
  rowDialog,
}: {
  mailbox: StalwartMailbox
  customer?: ReactNode
  rowDialog?: MailRowDialogControls
}) {
  return (
    <MailDetailsSheet
      name={mailbox.email}
      description="Postfachdetails"
      rowDialog={rowDialog}
    >
      <MailDetailFields
        title="Postfach"
        fields={[
          ["Anzeigename", mailbox.displayName || "–"],
          ["Domain", mailbox.domain || "–"],
          ...(customer ? [["Kunde", customer] as [string, ReactNode]] : []),
          ["Status", <MailStatus key="status" status={mailbox.status} />],
          ...(mailbox.exportUntil
            ? [
                ["ZIP-Export bis", formatDateTime(mailbox.exportUntil)] as [
                  string,
                  ReactNode,
                ],
              ]
            : []),
        ]}
      />
      <section className="space-y-2">
        <h3 className="font-medium">Aliase</h3>
        {mailbox.aliases.length > 0 ? (
          <ul className="divide-y rounded-lg border bg-card">
            {mailbox.aliases.map((alias) => (
              <li key={alias} className="px-3 py-2.5 wrap-anywhere">
                {alias}
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-muted-foreground">Keine Aliase hinterlegt.</p>
        )}
      </section>
      <StorageDetails used={mailbox.usedMb} {...mailboxStorageLimit(mailbox)} />
      <section className="space-y-2">
        <h3 className="font-medium">Paket &amp; Laufzeit</h3>
        <div className="rounded-lg border bg-card p-3">
          {mailbox.package ? (
            <MailboxContract plan={mailbox.package} />
          ) : (
            <p className="text-muted-foreground">Kein Paket verknüpft.</p>
          )}
        </div>
      </section>
      <DirectoryTimestamps
        createdAt={mailbox.createdAt}
        lastSyncedAt={mailbox.lastSyncedAt}
      />
    </MailDetailsSheet>
  )
}

export function DomainDetails({
  domain,
  customer,
  mailboxCount,
}: {
  domain: StalwartDomain
  customer?: ReactNode
  mailboxCount: ReactNode
}) {
  return (
    <MailDetailsSheet name={domain.name} description="Domaindetails">
      <MailDetailFields
        title="Domain"
        fields={[
          ["Beschreibung", domain.description || "–"],
          ...(customer ? [["Kunde", customer] as [string, ReactNode]] : []),
          ["Status", <MailStatus key="status" status={domain.status} />],
          ["Postfächer", mailboxCount],
        ]}
      />
      <StorageDetails
        used={domain.usedStorageMb}
        quota={domain.quotaStorageMb}
      />
      <DirectoryTimestamps
        createdAt={domain.createdAt}
        lastSyncedAt={domain.lastSyncedAt}
      />
    </MailDetailsSheet>
  )
}

type Tenant = StalwartTenantDirectory["items"][number]

export function tenantStorage(tenant: Tenant) {
  return {
    used: Math.ceil(tenant.usedDiskQuota / 1024 ** 2),
    quota: tenant.mailboxQuotaMb,
  }
}

export function TenantDetails({ tenant }: { tenant: Tenant }) {
  return (
    <MailDetailsSheet name={tenant.name} description="Tenantdetails">
      <MailDetailFields
        title="Tenant"
        fields={[
          ["Zugeordnete Domains", tenant.domainCount],
          [
            "Serverlimit",
            tenant.quotas?.maxDiskQuota
              ? formatMB(Math.ceil(tenant.quotas.maxDiskQuota / 1024 ** 2))
              : "–",
          ],
          [
            "Angelegt am",
            tenant.createdAt ? formatDateTime(tenant.createdAt) : "–",
          ],
        ]}
      />
      <StorageDetails {...tenantStorage(tenant)} />
    </MailDetailsSheet>
  )
}
