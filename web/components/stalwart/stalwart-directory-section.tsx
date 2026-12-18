"use client"

import { FieldScope } from "@/components/ui/field-scope"
import { MailboxRulesDialog } from "@/components/stalwart/mailbox-rules"
import {
  RowDialogItem,
  RowDialogMenu,
  RowDialogs,
} from "@/components/row-dialogs"

import { DomainEditDialog } from "@/components/stalwart/directory-edit-dialog"

import {
  Building2Icon,
  GlobeIcon,
  HardDriveIcon,
  Link2Icon,
  MailIcon,
  PackageIcon,
  PanelRightIcon,
  PencilIcon,
  PlaneIcon,
  RefreshCwIcon,
  ServerIcon,
  Trash2Icon,
} from "lucide-react"
import Link from "next/link"
import { useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  assignStalwartDomain,
  assignStalwartMailbox,
  deleteDirectoryMailbox,
  deleteStalwartDomain,
  syncStalwartDirectory,
} from "@/components/stalwart/actions"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { MetricCard } from "@/components/overview"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import {
  DirectoryCreateDialog,
  type CustomerOption,
} from "@/components/stalwart/directory-create-dialog"
import {
  DomainDetails,
  MailboxDetails,
  MailStorageSummary,
  MailboxStorageSummary,
} from "@/components/stalwart/mail-directory-details"
import {
  formatMB,
  MailboxContract,
  MailListCell,
  MailStatus,
} from "@/components/stalwart/mailbox-cells"
import { MailboxPackageDialog } from "@/components/stalwart/mailbox-package-dialog"
import { StalwartSettingsButton } from "@/components/stalwart/stalwart-settings-button"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  MailRowAction,
  MailRowActions,
} from "@/components/stalwart/mail-row-actions"
import { DropdownMenuSeparator } from "@/components/ui/dropdown-menu"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import type {
  StalwartDirectoryOverview,
  StalwartDomain,
  StalwartMailbox,
  StalwartPackage,
  StalwartTenantDirectory,
} from "@/lib/api"

import { fieldName } from "@/lib/filters"
import { formatDateTime } from "@/lib/dates"
import { pageNumber, perPage } from "@/lib/paging"

const UNASSIGNED_VALUE = "__unassigned__"
const domainPageParam = "domains"

export function StalwartDirectorySection({
  view,
  overview,
  customers,
  packages,
  canManage,
  canEditDomains,
  tenants,
}: {
  view: "mailboxes" | "domains"
  overview: StalwartDirectoryOverview
  customers: CustomerOption[]
  packages: StalwartPackage[]
  canManage: boolean
  canEditDomains?: boolean
  tenants?: StalwartTenantDirectory["items"]
}) {
  const router = useRouter()
  const params = useSearchParams()
  const isDomains = view === "domains"
  const [syncing, setSyncing] = React.useState(false)
  const [saving, setSaving] = React.useState(false)
  const [packageMailbox, setPackageMailbox] =
    React.useState<StalwartMailbox | null>(null)

  React.useEffect(() => {
    if (!overview.configured) return
    const refresh = () => {
      if (document.visibilityState === "visible") router.refresh()
    }
    const timer = window.setInterval(refresh, 60_000)
    document.addEventListener("visibilitychange", refresh)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener("visibilitychange", refresh)
    }
  }, [overview.configured, router])

  // Domain-Verknüpfung Dialog (inkl. Option alle Postfächer der Domain mitzuverknüpfen)
  const [assignDomainTarget, setAssignDomainTarget] =
    React.useState<StalwartDomain | null>(null)
  const [assignDomainCustomerId, setAssignDomainCustomerId] =
    React.useState(UNASSIGNED_VALUE)
  const [assignDomainMailboxes, setAssignDomainMailboxes] = React.useState(true)

  // Postfach-Verknüpfung Dialog
  const [assignMbTarget, setAssignMbTarget] =
    React.useState<StalwartMailbox | null>(null)
  const [assignMbCustomerId, setAssignMbCustomerId] =
    React.useState(UNASSIGNED_VALUE)

  const matches = (
    {
      customerId,
      status,
    }: Pick<StalwartMailbox | StalwartDomain, "customerId" | "status">,
    fields: string[],
    param = "page"
  ) => {
    const assignment = params.get(fieldName(param, "assignment"))
    if (
      (assignment === "assigned" && !customerId) ||
      (assignment === "unassigned" && customerId)
    )
      return false
    const wantedStatus = params.get(fieldName(param, "status"))
    if (wantedStatus && wantedStatus !== status) return false
    const query = params.get(fieldName(param, "q"))?.trim().toLowerCase() ?? ""
    return fields.join(" ").toLowerCase().includes(query)
  }
  const selectedDomain = params.get("domain")
  const filteredMailboxes = overview.mailboxes.filter(
    (mb) =>
      (!selectedDomain || mb.domain?.toLowerCase() === selectedDomain) &&
      matches(mb, [
        mb.email,
        mb.displayName,
        mb.domain ?? "",
        mb.customerName ?? "",
        mb.package?.name ?? "",
        ...mb.aliases,
      ])
  )
  const filteredDomains = overview.domains.filter((dom) =>
    matches(
      dom,
      [dom.name, dom.description, dom.customerName ?? ""],
      domainPageParam
    )
  )
  const paging = Object.fromEntries(params)
  const mailboxOffset = (pageNumber(paging) - 1) * perPage
  const domainOffset = (pageNumber(paging, domainPageParam) - 1) * perPage

  function domainMailboxesHref(domain: string) {
    return `/mail/mailboxes?${new URLSearchParams({ domain: domain.toLowerCase() })}`
  }

  async function removeEntry(kind: "domain" | "mailbox", id: string) {
    const result =
      kind === "domain"
        ? await deleteStalwartDomain(id)
        : await deleteDirectoryMailbox(id)
    if (!result.ok) {
      toast.error(result.error)
      return
    }
    toast.success(kind === "domain" ? "Domain gelöscht." : "Postfach gelöscht.")
    router.refresh()
  }

  async function handleSyncAll() {
    setSyncing(true)
    try {
      const res = await syncStalwartDirectory()
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      if (res.overview.lastError) {
        toast.error(res.overview.lastError)
      } else {
        toast.success(
          `Synchronisiert: ${res.overview.syncedDomains ?? res.overview.domains.length} Domains, ${res.overview.syncedMailboxes ?? res.overview.mailboxes.length} Postfächer.`
        )
      }
      router.refresh()
    } finally {
      setSyncing(false)
    }
  }

  function openAssignDomain(dom: StalwartDomain) {
    setAssignDomainTarget(dom)
    setAssignDomainCustomerId(dom.customerId ?? UNASSIGNED_VALUE)
    setAssignDomainMailboxes(true)
  }

  async function handleSaveAssignDomain(e: React.FormEvent) {
    e.preventDefault()
    if (!assignDomainTarget) return
    setSaving(true)
    try {
      const targetCustomer =
        assignDomainCustomerId === UNASSIGNED_VALUE
          ? null
          : assignDomainCustomerId
      const res = await assignStalwartDomain(
        assignDomainTarget.id,
        targetCustomer,
        assignDomainMailboxes
      )
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success(
        targetCustomer
          ? `Domain ${assignDomainTarget.name} mit Kunde verknüpft.`
          : `Kundenzuordnung von ${assignDomainTarget.name} entfernt.`
      )
      setAssignDomainTarget(null)
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  function openAssignMailbox(mb: StalwartMailbox) {
    setAssignMbTarget(mb)
    setAssignMbCustomerId(mb.customerId ?? UNASSIGNED_VALUE)
  }

  async function handleSaveAssignMailbox(e: React.FormEvent) {
    e.preventDefault()
    if (!assignMbTarget) return
    setSaving(true)
    try {
      const targetCustomer =
        assignMbCustomerId === UNASSIGNED_VALUE ? null : assignMbCustomerId
      const res = await assignStalwartMailbox(assignMbTarget.id, targetCustomer)
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success(
        targetCustomer
          ? `Postfach ${assignMbTarget.email} mit Kunde verknüpft.`
          : `Kundenzuordnung von ${assignMbTarget.email} entfernt.`
      )
      setAssignMbTarget(null)
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        icon={isDomains ? GlobeIcon : MailIcon}
        title={isDomains ? "Domains" : "Postfächer"}
      >
        {canManage && overview.configured && (
          <Button
            type="button"
            variant="outline"
            disabled={syncing}
            onClick={handleSyncAll}
          >
            <RefreshCwIcon
              aria-hidden
              className={`size-4 ${syncing ? "animate-spin" : ""}`}
            />
            <span className="max-sm:sr-only">
              {syncing ? "Synchronisiere …" : "Jetzt synchronisieren"}
            </span>
          </Button>
        )}
        {canManage && (
          <DirectoryCreateDialog isDomains={isDomains} customers={customers} />
        )}
        <StalwartSettingsButton />
      </PageHeader>

      <section
        aria-label="E-Mail-Statistik"
        className="grid auto-rows-fr gap-px overflow-hidden rounded-xl border bg-card *:rounded-none *:border-0 *:shadow-[1px_0_0_0_var(--color-border),0_1px_0_0_var(--color-border)] sm:grid-cols-2 lg:grid-cols-4"
      >
        <MetricCard
          icon={GlobeIcon}
          label="Domains"
          value={overview.stats.totalDomains}
          description={`${overview.stats.assignedDomains} verknüpft · ${overview.stats.unassignedDomains} offen`}
        />
        <MetricCard
          icon={MailIcon}
          label="Postfächer"
          value={overview.stats.totalMailboxes}
          description={`${overview.stats.assignedMailboxes} verknüpft · ${overview.stats.unassignedMailboxes} offen`}
        />
        <MetricCard
          icon={HardDriveIcon}
          label="Speicher gesamt"
          value={formatMB(overview.stats.totalUsedMb)}
          description={
            overview.stats.totalQuotaMb > 0
              ? `${formatMB(overview.stats.totalQuotaMb)} gemeldetes Kontingent`
              : "Kein Speicherlimit gemeldet"
          }
        />
        <MetricCard
          icon={ServerIcon}
          label="Stalwart-Server"
          value={
            overview.lastError ? (
              <span className="text-base text-warning">
                Abgleich fehlgeschlagen
              </span>
            ) : overview.configured ? (
              <span className="text-xl text-success uppercase xl:text-2xl">
                Verfügbar
              </span>
            ) : (
              <span className="text-base">Nicht verbunden</span>
            )
          }
          description={
            overview.lastSyncedAt ? (
              <>
                Zuletzt synchronisiert:{" "}
                <time dateTime={overview.lastSyncedAt}>
                  {formatDateTime(overview.lastSyncedAt)}
                </time>
              </>
            ) : overview.configured ? (
              "Erster Abgleich ausstehend"
            ) : (
              "Unter Integrationen → E-Mail konfigurieren"
            )
          }
        />
      </section>

      {!isDomains ? (
        <ListView>
          <ListToolbar
            list="mailboxes"
            extraFilters={
              overview.domains.length > 0 || selectedDomain
                ? [
                    {
                      name: "domain",
                      label: "Domain",
                      options: overview.domains.map((domain) => [
                        domain.name.toLowerCase(),
                        domain.name,
                      ]),
                    },
                  ]
                : []
            }
          />
          <DataTable
            columns={[
              "Postfach",
              "Kunde",
              "Speicher",
              "Paket & Laufzeit",
              "Status",
              "",
            ]}
            empty={
              overview.mailboxes.length === 0
                ? "Noch keine Postfächer erfasst."
                : "Keine passenden Postfächer."
            }
            rows={filteredMailboxes
              .slice(mailboxOffset, mailboxOffset + perPage)
              .map((mb) => {
                const customer = (
                  <CustomerAssignment
                    id={mb.customerId}
                    name={mb.customerName}
                  />
                )

                return [
                  <MailListCell
                    key="name"
                    primary={mb.email}
                    secondary={
                      mb.displayName !== mb.email ? mb.displayName : undefined
                    }
                  />,
                  <React.Fragment key="customer">{customer}</React.Fragment>,
                  <MailboxStorageSummary key="storage" mailbox={mb} />,
                  mb.package ? (
                    <Tooltip key="contract">
                      <TooltipTrigger
                        // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- Tooltip muss per Tastatur erreichbar sein
                        render={<span tabIndex={0} className="font-medium" />}
                      >
                        {mb.package.name}
                      </TooltipTrigger>
                      <TooltipContent>
                        <MailboxContract plan={mb.package} />
                      </TooltipContent>
                    </Tooltip>
                  ) : (
                    <span
                      key="contract"
                      className="text-xs text-muted-foreground"
                    >
                      –
                    </span>
                  ),
                  <MailStatus key="status" status={mb.status} />,
                  <RowDialogs key={mb.id}>
                    <MailboxDetails mailbox={mb} customer={customer} />
                    {canManage && (
                      <MailboxRulesDialog id={mb.id} email={mb.email} />
                    )}
                    {canManage ? (
                      <DirectoryActions
                        label={mb.email}
                        rules
                        assigned={Boolean(mb.customerId)}
                        onAssign={() => openAssignMailbox(mb)}
                        onPackage={
                          mb.customerId
                            ? () => setPackageMailbox(mb)
                            : undefined
                        }
                        onDelete={() => removeEntry("mailbox", mb.id)}
                      />
                    ) : (
                      <RowDialogMenu label={mb.email}>
                        <DetailsItem />
                      </RowDialogMenu>
                    )}
                  </RowDialogs>,
                ]
              })}
          />
          <Pager total={filteredMailboxes.length} />
        </ListView>
      ) : (
        <ListView>
          <ListToolbar list="mailDomains" param={domainPageParam} />
          <DataTable
            columns={[
              "Domain",
              "Kunde",
              "Postfächer",
              "Speicher",
              "Status",
              "",
            ]}
            empty={
              overview.domains.length === 0
                ? "Noch keine Domains erfasst."
                : "Keine passenden Domains."
            }
            rows={filteredDomains
              .slice(domainOffset, domainOffset + perPage)
              .map((dom) => {
                const customer = (
                  <CustomerAssignment
                    id={dom.customerId}
                    name={dom.customerName}
                  />
                )
                const mailboxCount = (
                  <Link
                    href={domainMailboxesHref(dom.name)}
                    scroll={false}
                    className="text-link tabular-nums hover:underline"
                    aria-label={`Postfächer von ${dom.name} anzeigen`}
                  >
                    {dom.mailboxCount}
                  </Link>
                )

                return [
                  <MailListCell key="domain" primary={dom.name} />,
                  <React.Fragment key="customer">{customer}</React.Fragment>,
                  <React.Fragment key="mailboxes">
                    {mailboxCount}
                  </React.Fragment>,
                  <MailStorageSummary
                    key="storage"
                    used={dom.usedStorageMb}
                    quota={dom.quotaStorageMb}
                  />,
                  <MailStatus key="status" status={dom.status} />,
                  <RowDialogs key={dom.id}>
                    <DomainDetails
                      domain={dom}
                      customer={customer}
                      mailboxCount={mailboxCount}
                    />
                    {canEditDomains && (
                      <DomainEditDialog domain={dom} tenants={tenants} />
                    )}
                    {canManage ? (
                      <DirectoryActions
                        label={dom.name}
                        assigned={Boolean(dom.customerId)}
                        edit={canEditDomains}
                        onAssign={() => openAssignDomain(dom)}
                        onDelete={() => removeEntry("domain", dom.id)}
                      />
                    ) : (
                      <RowDialogMenu label={dom.name}>
                        <DetailsItem />
                        {canEditDomains && <EditItem />}
                      </RowDialogMenu>
                    )}
                  </RowDialogs>,
                ]
              })}
          />
          <Pager total={filteredDomains.length} param={domainPageParam} />
        </ListView>
      )}

      {packageMailbox && (
        <MailboxPackageDialog
          mailbox={packageMailbox}
          packages={packages}
          onClose={() => setPackageMailbox(null)}
        />
      )}

      {/* Dialog: Domain mit Kunde verknüpfen */}
      <Dialog
        open={Boolean(assignDomainTarget)}
        onOpenChange={(open) => !open && setAssignDomainTarget(null)}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              Domain verknüpfen: {assignDomainTarget?.name}
            </DialogTitle>
            <DialogDescription>
              Ordne diese Domain einem Kunden zu, damit sie im Kunden-Workspace
              und Kundenportal erscheint.
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSaveAssignDomain} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Kunde</Label>
              <Select
                value={assignDomainCustomerId}
                onValueChange={(v) =>
                  setAssignDomainCustomerId(v || UNASSIGNED_VALUE)
                }
              >
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Kunde wählen" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={UNASSIGNED_VALUE}>
                    Kein Kunde (Zuordnung aufheben)
                  </SelectItem>
                  {customers.map((c) => (
                    <SelectItem key={c.id} value={c.id}>
                      {c.name}
                      {c.number ? ` (${c.number})` : ""}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </FieldScope>

            {assignDomainTarget && assignDomainTarget.mailboxCount > 0 && (
              <label className="flex items-start gap-2.5 rounded-lg border bg-muted/30 p-3 text-sm">
                <Checkbox
                  checked={assignDomainMailboxes}
                  onCheckedChange={(v) => setAssignDomainMailboxes(Boolean(v))}
                  className="mt-0.5"
                />
                <span>
                  Auch alle{" "}
                  <strong>{assignDomainTarget.mailboxCount} Postfächer</strong>{" "}
                  unter <code>@{assignDomainTarget.name}</code> entsprechend
                  zuordnen
                </span>
              </label>
            )}

            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setAssignDomainTarget(null)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere …" : "Speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Dialog: Postfach mit Kunde verknüpfen */}
      <Dialog
        open={Boolean(assignMbTarget)}
        onOpenChange={(open) => !open && setAssignMbTarget(null)}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              Postfach verknüpfen: {assignMbTarget?.email}
            </DialogTitle>
            <DialogDescription>
              Wähle den Kunden aus, dem dieses Postfach zugeordnet werden soll.
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSaveAssignMailbox} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Kunde</Label>
              <Select
                value={assignMbCustomerId}
                onValueChange={(v) =>
                  setAssignMbCustomerId(v || UNASSIGNED_VALUE)
                }
              >
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Kunde wählen" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={UNASSIGNED_VALUE}>
                    Kein Kunde (Zuordnung aufheben)
                  </SelectItem>
                  {customers.map((c) => (
                    <SelectItem key={c.id} value={c.id}>
                      {c.name}
                      {c.number ? ` (${c.number})` : ""}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </FieldScope>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setAssignMbTarget(null)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Speichere …" : "Speichern"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function CustomerAssignment({
  id,
  name,
}: {
  id: string | null
  name?: string
}) {
  return id ? (
    <Link
      href={`/customers/${id}?tab=subscriptions`}
      className="inline-flex items-center gap-1.5 text-link hover:underline"
    >
      <Building2Icon className="size-3.5 shrink-0" />
      {name || "Kunde öffnen"}
    </Link>
  ) : (
    <Badge variant="outline">Ohne Kunde</Badge>
  )
}

function DetailsItem() {
  return (
    <RowDialogItem name="details">
      <PanelRightIcon aria-hidden />
      Details
    </RowDialogItem>
  )
}

function EditItem() {
  return (
    <RowDialogItem name="edit">
      <PencilIcon aria-hidden />
      Bearbeiten
    </RowDialogItem>
  )
}

function DirectoryActions({
  label,
  assigned,
  edit = false,
  rules = false,
  onAssign,
  onPackage,
  onDelete,
}: {
  label: string
  assigned: boolean
  /** Eintrag „Abwesenheit und Weiterleitung“ (nur Postfächer). */
  rules?: boolean
  /** Eintrag „Bearbeiten“ für den Bearbeiten-Dialog der Zeile. */
  edit?: boolean
  onAssign: () => void
  onPackage?: () => void
  onDelete: () => Promise<void>
}) {
  return (
    <MailRowActions label={label}>
      <DetailsItem />
      {edit && <EditItem />}
      {rules && (
        <RowDialogItem name="rules">
          <PlaneIcon aria-hidden />
          Abwesenheit und Weiterleitung
        </RowDialogItem>
      )}
      <DropdownMenuSeparator />
      <MailRowAction onClick={onAssign}>
        <Link2Icon aria-hidden />
        {assigned ? "Kundenzuordnung ändern" : "Kunden zuordnen"}
      </MailRowAction>
      {onPackage && (
        <MailRowAction onClick={onPackage}>
          <PackageIcon aria-hidden />
          Paket und Laufzeit
        </MailRowAction>
      )}
      <DropdownMenuSeparator />
      <MailRowAction variant="destructive" onClick={onDelete}>
        <Trash2Icon aria-hidden />
        Löschen
      </MailRowAction>
    </MailRowActions>
  )
}
