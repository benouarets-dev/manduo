"use client"

import { useRowDialog } from "@/components/row-dialogs"

import { PencilIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import { useState, useTransition, type ReactNode } from "react"
import { toast } from "sonner"

import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import { IconTip } from "@/components/icon-tip"
import {
  updateStalwartDomain,
  updateStalwartTenant,
} from "@/components/stalwart/actions"
import { formatMB } from "@/components/stalwart/mailbox-cells"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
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
import type { StalwartDomain, StalwartTenantDirectory } from "@/lib/api"
import type { FormState } from "@/lib/form"

type Tenant = StalwartTenantDirectory["items"][number]
const unassigned = "__unassigned__"
const statusOptions = [
  { value: "active", label: "Aktiv" },
  { value: "suspended", label: "Pausiert" },
]

export function DomainEditDialog({
  domain,
  tenants,
}: {
  domain: StalwartDomain
  tenants?: Tenant[]
}) {
  const tenantOptions = [
    { value: unassigned, label: "Kein Tenant" },
    ...(tenants ?? []).map(({ id, name }) => ({ value: id, label: name })),
  ]
  if (
    domain.memberTenantId &&
    !tenantOptions.some(({ value }) => value === domain.memberTenantId)
  ) {
    tenantOptions.push({
      value: domain.memberTenantId,
      label: "Aktuell zugeordneter Tenant",
    })
  }

  return (
    <DirectoryEditDialog
      title="Domain bearbeiten"
      name={domain.name}
      save={(form) => {
        const selected = form.get("tenant")
        return updateStalwartDomain(domain.id, {
          description: String(form.get("description") ?? ""),
          status: form.get("status") === "suspended" ? "suspended" : "active",
          memberTenantId:
            typeof selected === "string"
              ? selected === unassigned
                ? null
                : selected
              : (domain.memberTenantId ?? null),
        })
      }}
    >
      <label className="grid gap-2 text-sm">
        Beschreibung
        <Input
          name="description"
          defaultValue={domain.description}
          maxLength={300}
        />
      </label>
      <div className="space-y-2">
        <Label htmlFor={`status-${domain.id}`}>Status</Label>
        <Select
          name="status"
          defaultValue={domain.status}
          items={statusOptions}
        >
          <SelectTrigger id={`status-${domain.id}`} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {statusOptions.map(({ value, label }) => (
              <SelectItem key={value} value={value}>
                {label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {tenants && (
        <div className="space-y-2">
          <Label htmlFor={`tenant-${domain.id}`}>Stalwart-Tenant</Label>
          <Select
            name="tenant"
            defaultValue={domain.memberTenantId ?? unassigned}
            items={tenantOptions}
          >
            <SelectTrigger id={`tenant-${domain.id}`} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {tenantOptions.map(({ value, label }) => (
                <SelectItem key={value} value={value}>
                  {label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}
      <p className="text-sm text-muted-foreground">
        Speicher aus aktiven Postfächern: {formatMB(domain.quotaStorageMb)}
      </p>
    </DirectoryEditDialog>
  )
}

export function TenantEditDialog({ tenant }: { tenant: Tenant }) {
  const row = useRowDialog("edit")
  return (
    <CreateDialog
      {...(row && {
        open: row.open,
        onOpenChange: row.onOpenChange,
        hideTrigger: true,
      })}
      trigger="Tenant bearbeiten"
      title="Tenant bearbeiten"
      description={tenant.name}
      icon={<PencilIcon aria-hidden />}
      action={updateStalwartTenant.bind(null, tenant.id)}
      submit="Änderungen speichern"
      saveAnywhere
      sections={[
        {
          value: "tenant",
          label: "Tenant-Daten",
          content: (
            <TextField
              name="name"
              label="Tenant-Name"
              defaultValue={tenant.name}
              pattern=".*\S.*"
              required
            />
          ),
        },
        {
          value: "storage",
          label: "Speicherlimit",
          content: <TenantStorageFields tenant={tenant} />,
        },
      ]}
    />
  )
}

function TenantStorageFields({ tenant }: { tenant: Tenant }) {
  return (
    <>
      <p className="text-sm text-muted-foreground">
        Beim vollständigen Abgleich setzt Manduo das Stalwart-Speicherlimit
        automatisch aus der Summe der aktiven Postfachlimits.
      </p>
      <p className="text-sm text-muted-foreground">
        Abgeleitetes Postfachkontingent: {formatMB(tenant.mailboxQuotaMb)} aus{" "}
        {tenant.domainCount} zugeordneten Domains.
      </p>
    </>
  )
}

function DirectoryEditDialog({
  title,
  name,
  children,
  save,
}: {
  title: string
  name: string
  children: ReactNode
  save: (form: FormData) => Promise<FormState>
}) {
  const router = useRouter()
  const row = useRowDialog("edit")
  const [ownOpen, setOwnOpen] = useState(false)
  const open = row?.open ?? ownOpen
  const setOpen = row?.onOpenChange ?? setOwnOpen
  const [error, setError] = useState("")
  const [pending, start] = useTransition()
  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        if (!pending) {
          setOpen(value)
          setError("")
        }
      }}
    >
      {!row && (
        <IconTip label={title}>
          <DialogTrigger
            render={
              <Button size="icon-sm" variant="ghost" aria-label={title} />
            }
          >
            <PencilIcon aria-hidden />
          </DialogTrigger>
        </IconTip>
      )}
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{name}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          action={(form) => {
            setError("")
            start(async () => {
              const result = await save(form)
              if (result.error) {
                setError(Object.values(result.errors ?? {})[0] ?? result.error)
                return
              }
              toast.success("Änderungen gespeichert.")
              setOpen(false)
              router.refresh()
            })
          }}
        >
          {children}
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button disabled={pending}>Änderungen speichern</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
