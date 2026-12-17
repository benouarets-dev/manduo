import {
  Building2Icon,
  GaugeIcon,
  HardDriveIcon,
  PanelRightIcon,
  PencilIcon,
  ServerIcon,
} from "lucide-react"
import type { Metadata } from "next"

import {
  RowDialogItem,
  RowDialogMenu,
  RowDialogs,
} from "@/components/row-dialogs"
import { TenantEditDialog } from "@/components/stalwart/directory-edit-dialog"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { MetricCard } from "@/components/overview"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  MailStorageSummary,
  TenantDetails,
  tenantStorage,
} from "@/components/stalwart/mail-directory-details"
import { formatMB, MailListCell } from "@/components/stalwart/mailbox-cells"
import { StalwartSettingsButton } from "@/components/stalwart/stalwart-settings-button"
import { TenantCreateDialog } from "@/components/stalwart/tenant-create-dialog"
import { TenantRefreshButton } from "@/components/stalwart/tenant-refresh-button"
import { Badge } from "@/components/ui/badge"
import { api, type Me, type StalwartTenantDirectory } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { pageNumber, perPage } from "@/lib/paging"
import { canManage, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Tenants" }

const directoryMessages = {
  disconnected: "Verbinde Stalwart unter Integrationen, um Tenants abzurufen.",
  credentials:
    "Der gespeicherte Stalwart-Zugang lässt sich nicht mehr lesen. Hinterlege ihn unter Integrationen neu.",
  unsupported:
    "Dieser Stalwart-Server stellt keine Tenant-Verwaltung bereit. Die Funktion gehört zu Stalwart Enterprise.",
  forbidden: "Der hinterlegte Stalwart-Zugang benötigt Leserechte für Tenants.",
  unavailable: "Stalwart konnte die Tenants gerade nicht liefern.",
}

export default async function Page({
  searchParams,
}: PageProps<"/mail/tenants">) {
  const me = await api<Me>("/v1/me")
  const allowed = canManage(me)
  const directory = allowed
    ? await optionalFeature(
        api<StalwartTenantDirectory>("/v1/stalwart/tenants")
      )
    : null

  const params = await searchParams
  const query =
    typeof params.q === "string" ? params.q.trim().toLowerCase() : ""
  const offset = (pageNumber(params) - 1) * perPage
  const items = (directory?.items ?? []).filter((tenant) =>
    tenant.name.toLowerCase().includes(query)
  )

  return (
    <div className="space-y-6">
      <PageHeader icon={Building2Icon} title="Tenants">
        {allowed &&
          directory?.status !== "disconnected" &&
          directory?.status !== "credentials" && <TenantRefreshButton />}
        {directory?.status === "ready" && <TenantCreateDialog />}
        {allowed && <StalwartSettingsButton />}
      </PageHeader>
      {directory?.status === "ready" ? (
        <>
          <TenantStatistics items={directory.items} />
          <ListView>
            <ListToolbar list="mailTenants" />
            <DataTable
              columns={["Tenant", "Speicher", "Erstellt", ""]}
              empty={
                query ? "Keine passenden Tenants." : "Keine Tenants angelegt."
              }
              rows={items.slice(offset, offset + perPage).map((tenant) => [
                <MailListCell key="name" primary={tenant.name} />,
                <MailStorageSummary key="storage" {...tenantStorage(tenant)} />,
                tenant.createdAt ? formatDate(tenant.createdAt) : "–",
                <RowDialogs key={tenant.id}>
                  <TenantDetails tenant={tenant} />
                  <TenantEditDialog tenant={tenant} />
                  <RowDialogMenu label={tenant.name}>
                    <RowDialogItem name="details">
                      <PanelRightIcon aria-hidden /> Details
                    </RowDialogItem>
                    <RowDialogItem name="edit">
                      <PencilIcon aria-hidden /> Bearbeiten
                    </RowDialogItem>
                  </RowDialogMenu>
                </RowDialogs>,
              ])}
            />
            <Pager total={items.length} />
          </ListView>
        </>
      ) : (
        <p className="rounded-xl border bg-card px-4 py-6 text-sm text-muted-foreground">
          {directory
            ? directoryMessages[directory.status]
            : allowed
              ? directoryMessages.unavailable
              : "Für diese Ansicht ist die Rolle Admin oder Inhaber erforderlich."}
        </p>
      )}
    </div>
  )
}

function TenantStatistics({
  items,
}: {
  items: StalwartTenantDirectory["items"]
}) {
  let usedBytes = 0
  let quotaMb = 0
  for (const tenant of items) {
    usedBytes += tenant.usedDiskQuota
    quotaMb += tenant.mailboxQuotaMb
  }

  return (
    <section
      aria-label="Tenant-Statistik"
      className="grid auto-rows-fr gap-px overflow-hidden rounded-xl border bg-card *:rounded-none *:border-0 *:shadow-[1px_0_0_0_var(--color-border),0_1px_0_0_var(--color-border)] sm:grid-cols-2 lg:grid-cols-4"
    >
      <MetricCard
        icon={Building2Icon}
        label="Tenants gesamt"
        value={items.length.toLocaleString("de-DE")}
        description="Im Stalwart-Verzeichnis"
      />
      <MetricCard
        icon={HardDriveIcon}
        label="Belegter Speicher"
        value={formatMB(Math.ceil(usedBytes / 1024 ** 2))}
        description="Über alle Tenants"
      />
      <MetricCard
        icon={GaugeIcon}
        label="Postfachkontingent"
        value={formatMB(quotaMb)}
        description={"Aus aktiven Postfächern der zugeordneten Domains"}
      />
      <MetricCard
        icon={ServerIcon}
        label="Stalwart-Server"
        value={<Badge variant="success">Verbunden</Badge>}
        description="Tenant-Verzeichnis verfügbar"
      />
    </section>
  )
}
