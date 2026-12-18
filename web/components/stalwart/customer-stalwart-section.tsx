"use client"

import { NewTabHint } from "@/components/new-tab-hint"
import { FieldScope } from "@/components/ui/field-scope"
import {
  ExternalLinkIcon,
  GlobeIcon,
  HardDriveIcon,
  MailIcon,
  PackageIcon,
  PlusIcon,
  RefreshCwIcon,
  ServerIcon,
  Trash2Icon,
} from "lucide-react"
import { useRouter, useSearchParams } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  addCustomerStalwartSub,
  createCustomerMailbox,
  deleteCustomerMailbox,
  deleteCustomerStalwartSub,
  syncCustomerMailboxes,
} from "@/components/stalwart/actions"
import { DataTable } from "@/components/data-table"
import { ListToolbar } from "@/components/list-toolbar"
import { ListView } from "@/components/list-view"
import { Pager } from "@/components/pager"
import {
  formatMB,
  mailboxBillingCycles,
  MailboxContract,
  MailboxName,
  MailboxStorage,
  MailStatus,
  packageBillingPeriodNote,
  UsageBar,
} from "@/components/stalwart/mailbox-cells"
import { MailServerSettings } from "@/components/stalwart/mail-server-settings"
import { MailboxPackageDialog } from "@/components/stalwart/mailbox-package-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type {
  CustomerStalwartOverview,
  StalwartMailbox,
  StalwartPackage,
} from "@/lib/api"

import { pageNumber, perPage } from "@/lib/paging"

const mailboxPageParam = "mailboxes"

export function CustomerStalwartSection({
  customerId,
  overview,
  packages = [],
  canManage = false,
}: {
  customerId?: string
  overview: CustomerStalwartOverview
  packages?: StalwartPackage[]
  canManage?: boolean
}) {
  const router = useRouter()
  const params = useSearchParams()
  const [syncing, setSyncing] = React.useState(false)
  const [packageMailbox, setPackageMailbox] =
    React.useState<StalwartMailbox | null>(null)

  // Paket zuweisen Dialog
  const [subOpen, setSubOpen] = React.useState(false)
  const [subPackageId, setSubPackageId] = React.useState(packages[0]?.id || "")
  const [subQty, setSubQty] = React.useState("1")
  const [subNote, setSubNote] = React.useState("")
  const subRequest = React.useRef<{ body: string; key: string } | null>(null)
  const selectedPackage = packages.find((pkg) => pkg.id === subPackageId)
  const [saving, setSaving] = React.useState(false)

  // Postfach anlegen Dialog
  const [mbOpen, setMbOpen] = React.useState(false)
  const [mbEmail, setMbEmail] = React.useState("")
  const [mbName, setMbName] = React.useState("")
  const [mbPassword, setMbPassword] = React.useState("")
  const [mbAliases, setMbAliases] = React.useState("")
  const [mbQuotaGB, setMbQuotaGB] = React.useState("10")

  async function handleSync() {
    if (!customerId) return
    setSyncing(true)
    try {
      const res = await syncCustomerMailboxes(customerId)
      if (!res.ok) {
        toast.error(res.error)
      } else {
        toast.success("Postfächer mit Stalwart synchronisiert.")
        router.refresh()
      }
    } finally {
      setSyncing(false)
    }
  }

  async function handleAddSub(e: React.FormEvent) {
    e.preventDefault()
    if (!customerId || !subPackageId) return
    setSaving(true)
    try {
      const input = {
        packageId: subPackageId,
        quantity: Math.max(1, Number.parseInt(subQty || "1", 10) || 1),
        status: "active" as const,
        note: subNote.trim(),
      }
      const body = JSON.stringify(input)
      if (subRequest.current?.body !== body) {
        subRequest.current = { body, key: crypto.randomUUID() }
      }
      const res = await addCustomerStalwartSub(
        customerId,
        input,
        subRequest.current.key
      )
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      subRequest.current = null
      toast.success("Paket zugewiesen.")
      setSubOpen(false)
      setSubQty("1")
      setSubNote("")
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  async function handleCreateMailbox(e: React.FormEvent) {
    e.preventDefault()
    if (!customerId) return
    const gb = Number.parseFloat(mbQuotaGB.replace(",", "."))
    const quotaMb =
      Number.isFinite(gb) && gb > 0 ? Math.round(gb * 1024) : 10240
    setSaving(true)
    try {
      const res = await createCustomerMailbox(customerId, {
        email: mbEmail.trim(),
        displayName: mbName.trim(),
        password: mbPassword.trim() || undefined,
        aliases: mbAliases
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
        quotaMb,
        status: "active",
      })
      if (!res.ok) {
        toast.error(res.error)
        return
      }
      toast.success("E-Mail-Postfach angelegt.")
      setMbOpen(false)
      setMbEmail("")
      setMbName("")
      setMbPassword("")
      setMbAliases("")
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  const hasMailboxQuota = overview.totalMailboxQuota > 0
  const hasStorageQuota = overview.totalStorageMb > 0
  const hasUnknownStorage = overview.mailboxes.some((mb) => mb.quotaMb <= 0)
  const hasAllocatedStorage =
    overview.allocatedStorageMb > 0 || !hasUnknownStorage
  const canAssignPackage = canManage && packages.length > 0

  const query = params.get("mailboxes_q")?.trim().toLowerCase() ?? ""
  const status = params.get("mailboxes_status")
  const mailboxes = overview.mailboxes.filter(
    (mb) =>
      (!status || status === mb.status) &&
      [mb.email, mb.displayName, ...mb.aliases].some((value) =>
        value.toLowerCase().includes(query)
      )
  )
  const mailboxOffset =
    (pageNumber(Object.fromEntries(params), mailboxPageParam) - 1) * perPage

  return (
    <div className="flex flex-col gap-5">
      {/* Kontingent-Übersichtskarten */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div className="rounded-xl border bg-card p-4">
          <div className="flex items-center justify-between text-xs text-muted-foreground">
            <span>Aktive Postfächer</span>
            <MailIcon className="size-4 text-foreground" />
          </div>
          <div className="mt-1.5 text-xl font-bold tabular-nums">
            {overview.usedMailboxes}
            {hasMailboxQuota && (
              <span className="text-muted-foreground">
                {" "}
                / {overview.totalMailboxQuota}
              </span>
            )}
          </div>
          {hasMailboxQuota && (
            <div className="mt-2">
              <UsageBar
                used={overview.usedMailboxes}
                total={overview.totalMailboxQuota}
              />
            </div>
          )}
          <div className="mt-1.5 text-xs text-muted-foreground">
            {!hasMailboxQuota
              ? "Kein Postfachkontingent gebucht"
              : overview.usedMailboxes > overview.totalMailboxQuota
                ? `${overview.usedMailboxes - overview.totalMailboxQuota} über dem gebuchten Kontingent`
                : `${overview.remainingMailboxes} noch verfügbar`}
          </div>
        </div>

        <div className="rounded-xl border bg-card p-4">
          <div className="flex items-center justify-between text-xs text-muted-foreground">
            <span>Zugewiesener Speicher</span>
            <HardDriveIcon className="size-4 text-foreground" />
          </div>
          <div className="mt-1.5 text-xl font-bold tabular-nums">
            {hasAllocatedStorage ? formatMB(overview.allocatedStorageMb) : "–"}
            {hasStorageQuota && !hasUnknownStorage && (
              <span className="text-muted-foreground">
                {" "}
                / {formatMB(overview.totalStorageMb)}
              </span>
            )}
          </div>
          {hasStorageQuota && !hasUnknownStorage && (
            <div className="mt-2">
              <UsageBar
                used={overview.allocatedStorageMb}
                total={overview.totalStorageMb}
              />
            </div>
          )}
          <div className="mt-1.5 text-xs text-muted-foreground">
            {hasUnknownStorage
              ? overview.allocatedStorageMb > 0
                ? "Summe der gemeldeten Speicherlimits"
                : "Stalwart meldet keine Speicherlimits"
              : !hasStorageQuota
                ? "Kein Speicherkontingent gebucht"
                : overview.allocatedStorageMb > overview.totalStorageMb
                  ? `${formatMB(overview.allocatedStorageMb - overview.totalStorageMb)} über dem gebuchten Kontingent`
                  : `${formatMB(overview.remainingStorageMb)} frei zuweisbar`}
          </div>
        </div>

        <div className="rounded-xl border bg-card p-4">
          <div className="flex items-center justify-between text-xs text-muted-foreground">
            <span>Belegter Speicher</span>
            <ServerIcon className="size-4 text-foreground" />
          </div>
          <div className="mt-1.5 text-xl font-bold tabular-nums">
            {formatMB(overview.usedStorageMb)}
          </div>
          {!hasUnknownStorage && overview.allocatedStorageMb > 0 && (
            <div className="mt-2">
              <UsageBar
                used={overview.usedStorageMb}
                total={overview.allocatedStorageMb}
              />
            </div>
          )}
          <div className="mt-1.5 text-xs text-muted-foreground">
            über {overview.mailboxes.length}{" "}
            {overview.mailboxes.length === 1 ? "Postfach" : "Postfächer"}
          </div>
        </div>
      </div>

      {/* Verknüpfte Domains */}
      {overview.domains && overview.domains.length > 0 && (
        <div className="space-y-3">
          <div className="flex items-center gap-2">
            <GlobeIcon className="size-4 text-muted-foreground" />
            <h3 className="text-sm font-semibold">
              Verknüpfte Domains ({overview.domains.length})
            </h3>
          </div>
          <div className="flex flex-wrap gap-2">
            {overview.domains.map((dom) => (
              <div
                key={dom.id}
                className="inline-flex items-center gap-2 rounded-lg border bg-card px-3 py-1.5 text-sm"
              >
                <span className="font-mono font-medium">{dom.name}</span>
                <Badge variant="secondary" className="text-[11px] tabular-nums">
                  {dom.mailboxCount}{" "}
                  {dom.mailboxCount === 1 ? "Postfach" : "Postfächer"}
                </Badge>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* E-Mail-Postfächer */}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold">
            E-Mail-Adressen &amp; Postfächer
          </h3>
          <div className="flex items-center gap-2">
            {overview.webmailUrl && (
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
                <ExternalLinkIcon aria-hidden className="size-4" />
                <NewTabHint />
                Webmail öffnen
              </Button>
            )}
            {canManage && overview.configured && (
              <Button
                type="button"
                variant="outline"
                disabled={syncing}
                onClick={handleSync}
              >
                <RefreshCwIcon
                  className={`size-4 ${syncing ? "animate-spin" : ""}`}
                />
                Synchronisieren
              </Button>
            )}
            {canManage && (
              <Button type="button" onClick={() => setMbOpen(true)}>
                <PlusIcon className="size-4" />
                Postfach anlegen
              </Button>
            )}
          </div>
        </div>

        <ListView>
          <ListToolbar list="customerMailboxes" param={mailboxPageParam} />
          <DataTable
            columns={[
              "Postfach",
              "Speicher",
              "Paket & Laufzeit",
              "Status",
              ...(canManage ? [""] : []),
            ]}
            empty={
              overview.mailboxes.length
                ? "Keine passenden Postfächer."
                : "Noch keine E-Mail-Postfächer eingerichtet."
            }
            rows={mailboxes
              .slice(mailboxOffset, mailboxOffset + perPage)
              .map((mb) => [
                <MailboxName key="name" mailbox={mb} />,
                <MailboxStorage
                  key="storage"
                  used={mb.usedMb}
                  quota={mb.quotaMb}
                />,
                <MailboxContract key="contract" plan={mb.package} />,
                <MailStatus key="status" status={mb.status} />,
                ...(canManage
                  ? [
                      <div key={mb.id} className="flex items-center gap-1">
                        {mb.customerId && (
                          <Button
                            type="button"
                            size="icon-xs"
                            variant="ghost"
                            aria-label={`Paket und Laufzeit für ${mb.email}`}
                            onClick={() => setPackageMailbox(mb)}
                          >
                            <PackageIcon />
                          </Button>
                        )}
                        <Button
                          type="button"
                          size="icon-xs"
                          variant="ghost"
                          aria-label={`${mb.email} löschen`}
                          onClick={async () => {
                            if (!customerId) return
                            const result = await deleteCustomerMailbox(
                              customerId,
                              mb.id
                            )
                            if (result.ok) {
                              toast.success("Postfach gelöscht.")
                              router.refresh()
                            } else {
                              toast.error(result.error)
                            }
                          }}
                        >
                          <Trash2Icon className="size-3.5 text-muted-foreground" />
                        </Button>
                      </div>,
                    ]
                  : []),
              ])}
          />
          <Pager total={mailboxes.length} param={mailboxPageParam} />
        </ListView>
      </div>
      {packageMailbox && (
        <MailboxPackageDialog
          mailbox={packageMailbox}
          packages={packages}
          onClose={() => setPackageMailbox(null)}
        />
      )}

      {/* Gebuchte Pakete */}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <PackageIcon className="size-4 text-muted-foreground" />
            <h3 className="text-sm font-semibold">Gebuchte Pakete</h3>
          </div>
          {canAssignPackage && (
            <Button
              type="button"
              variant="outline"
              onClick={() => setSubOpen(true)}
            >
              <PlusIcon className="size-4" />
              Paket zuweisen
            </Button>
          )}
        </div>

        <DataTable
          columns={[
            "Paket",
            "Artikel",
            "Menge",
            "Kontingent gesamt",
            "Status",
            ...(canManage ? [""] : []),
          ]}
          empty="Noch keine E-Mail-Pakete zugewiesen."
          rowKeys={overview.subscriptions.map((sub) => sub.id)}
          rows={overview.subscriptions.map((sub) => [
            <div
              key="package"
              className="flex flex-wrap items-center gap-2 font-medium"
            >
              {sub.packageName}
              <Badge variant="outline">{sub.service}</Badge>
            </div>,
            <span key="article" className="text-muted-foreground">
              {sub.articleNumber
                ? `${sub.articleNumber} · ${sub.articleName}`
                : "–"}
            </span>,
            <span key="quantity" className="tabular-nums">
              {sub.quantity}×
            </span>,
            <span key="quota" className="tabular-nums">
              {sub.mailboxCount > 0 && (
                <span className="mr-2 font-medium">
                  {sub.mailboxCount * sub.quantity} Postfächer
                </span>
              )}
              <span className="text-muted-foreground">
                {formatMB(sub.quotaMb * sub.quantity)}
              </span>
            </span>,
            <Badge key="status" variant="secondary">
              {sub.status === "active" ? "Aktiv" : sub.status}
            </Badge>,
            ...(canManage
              ? [
                  <Button
                    key="actions"
                    type="button"
                    size="icon-xs"
                    variant="ghost"
                    aria-label="Paket entfernen"
                    onClick={async () => {
                      if (!customerId) return
                      const r = await deleteCustomerStalwartSub(
                        customerId,
                        sub.id
                      )
                      if (r.ok) {
                        toast.success("Paket entfernt.")
                        router.refresh()
                      } else {
                        toast.error(r.error)
                      }
                    }}
                  >
                    <Trash2Icon className="size-3.5 text-muted-foreground" />
                  </Button>,
                ]
              : []),
          ])}
        />
      </div>

      <MailServerSettings
        imapHost={overview.imapHost}
        smtpHost={overview.smtpHost}
      />

      {/* Dialog: Paket zuweisen */}
      <Dialog open={subOpen} onOpenChange={setSubOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Paket zuweisen</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleAddSub} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>Paket</Label>
              <Select
                value={subPackageId}
                onValueChange={(v) => v && setSubPackageId(v)}
              >
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Paket auswählen" />
                </SelectTrigger>
                <SelectContent>
                  {packages.map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      {p.name} · {mailboxBillingCycles[p.billingCycle]} ·{" "}
                      {p.service}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </FieldScope>
            <div className="grid grid-cols-2 gap-3">
              <FieldScope className="space-y-1.5">
                <Label>Menge</Label>
                <Input
                  type="number"
                  min={1}
                  value={subQty}
                  onChange={(e) => setSubQty(e.target.value)}
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Notiz (optional)</Label>
                <Input
                  value={subNote}
                  onChange={(e) => setSubNote(e.target.value)}
                />
              </FieldScope>
            </div>
            {selectedPackage &&
              (selectedPackage.articlePriceCents ?? 0) > 0 &&
              selectedPackage.billingCycle !== "one_time" && (
                <p className="text-sm text-muted-foreground">
                  {packageBillingPeriodNote[selectedPackage.billingCycle]}
                </p>
              )}
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setSubOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Weise zu…" : "Zuweisen"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Dialog: Postfach anlegen */}
      <Dialog open={mbOpen} onOpenChange={setMbOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>E-Mail-Postfach anlegen</DialogTitle>
          </DialogHeader>
          <form onSubmit={handleCreateMailbox} className="space-y-4">
            <FieldScope className="space-y-1.5">
              <Label>E-Mail-Adresse *</Label>
              <Input
                type="email"
                required
                value={mbEmail}
                onChange={(e) => setMbEmail(e.target.value)}
                placeholder="name@kundendomain.de"
              />
            </FieldScope>
            <FieldScope className="space-y-1.5">
              <Label>Anzeigename</Label>
              <Input
                value={mbName}
                onChange={(e) => setMbName(e.target.value)}
                placeholder="Max Mustermann"
              />
            </FieldScope>
            <div className="grid grid-cols-2 gap-3">
              <FieldScope className="space-y-1.5">
                <Label>Speicher-Kontingent (GB)</Label>
                <Input
                  value={mbQuotaGB}
                  onChange={(e) => setMbQuotaGB(e.target.value)}
                  placeholder="10"
                />
              </FieldScope>
              <FieldScope className="space-y-1.5">
                <Label>Initial-Passwort (optional)</Label>
                <Input
                  type="password"
                  autoComplete="new-password"
                  value={mbPassword}
                  onChange={(e) => setMbPassword(e.target.value)}
                  placeholder="Für Stalwart-Login"
                />
              </FieldScope>
            </div>
            <FieldScope className="space-y-1.5">
              <Label>Aliase (kommagetrennt, optional)</Label>
              <Input
                value={mbAliases}
                onChange={(e) => setMbAliases(e.target.value)}
                placeholder="info@kundendomain.de, kontakt@kundendomain.de"
              />
            </FieldScope>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setMbOpen(false)}
              >
                Abbrechen
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? "Lege an…" : "Postfach anlegen"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
