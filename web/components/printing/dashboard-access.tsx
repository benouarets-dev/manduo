"use client"

import { CopyIcon, KeyRoundIcon, PlusIcon, ShieldCheckIcon } from "lucide-react"
import * as React from "react"
import { toast } from "sonner"
import { encode } from "uqr"

import { ConfirmAction } from "@/components/confirm-action"
import { DataTable } from "@/components/data-table"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Spinner } from "@/components/ui/spinner"
import type {
  PrintGateway,
  PrintGatewayDashboardKey,
  PrintGatewayDashboardKeyCreated,
} from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

import {
  createDashboardKey,
  deleteDashboardKey,
  listDashboardKeys,
} from "./actions"

/** QR-Code der otpauth-Adresse, nur im Browser erzeugt und nirgends gespeichert. */
function OtpQr({ value }: { value: string }) {
  const qr = React.useMemo(
    () => encode(value, { ecc: "M", border: 2 }),
    [value]
  )
  const cells: React.ReactNode[] = []
  qr.data.forEach((row, y) =>
    row.forEach((dark, x) => {
      if (dark)
        cells.push(<rect key={`${x}-${y}`} x={x} y={y} width={1} height={1} />)
    })
  )
  return (
    <svg
      viewBox={`0 0 ${qr.size} ${qr.size}`}
      className="size-48 rounded-lg bg-white fill-black"
      shapeRendering="crispEdges"
      role="img"
      aria-label="QR-Code für die Authenticator-App"
    >
      {cells}
    </svg>
  )
}

/** Base32 in Vierergruppen, damit es sich abtippen lässt. */
function groups(secret: string) {
  return secret.match(/.{1,4}/g)?.join(" ") ?? secret
}

/**
 * Dashboard-Zugang eines Gateways: Admins melden sich im lokalen Gateway-Dashboard mit einem
 * Einmalcode aus der Authenticator-App an. Manduo überträgt die Schlüssel über die bestehende
 * Verbindung; das Gateway prüft die Codes selbst, auch wenn Manduo nicht erreichbar ist.
 */
export function DashboardAccess({ gateway }: { gateway: PrintGateway }) {
  const [open, setOpen] = React.useState(false)
  const [keys, setKeys] = React.useState<PrintGatewayDashboardKey[] | null>(
    null
  )
  const [label, setLabel] = React.useState("")
  const [created, setCreated] =
    React.useState<PrintGatewayDashboardKeyCreated | null>(null)
  const [busy, setBusy] = React.useState(false)

  const load = React.useCallback(async () => {
    const res = await listDashboardKeys(gateway.id)
    if (res.ok) setKeys(res.data.items)
    else toast.error(res.error)
  }, [gateway.id])

  const supported = gateway.dashboardTotp

  return (
    <>
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          setKeys(null)
          setOpen(true)
          void load()
        }}
      >
        <ShieldCheckIcon aria-hidden /> Dashboard-Zugang
      </Button>
      <Dialog
        open={open}
        onOpenChange={(value) => {
          setOpen(value)
          if (!value) {
            setCreated(null)
            setLabel("")
          }
        }}
      >
        <DialogContent className="sm:max-w-xl">
          {created ? (
            <>
              <DialogHeader>
                <DialogTitle>Zugang „{created.label}“ erzeugt</DialogTitle>
                <DialogDescription>
                  Scanne den Code mit einer Authenticator-App und melde dich im
                  Gateway-Dashboard mit dem sechsstelligen Code an. Der
                  Schlüssel wird nur jetzt angezeigt.
                </DialogDescription>
              </DialogHeader>
              <div className="flex flex-col items-center gap-4 sm:flex-row sm:items-start">
                <OtpQr value={created.otpauthUrl} />
                <div className="min-w-0 space-y-2 text-sm">
                  <p className="text-muted-foreground">
                    Ohne Kamera: Schlüssel von Hand eingeben (zeitbasiert, 6
                    Stellen, 30 Sekunden, SHA1).
                  </p>
                  <button
                    type="button"
                    className="flex w-full items-center gap-2 rounded-lg border bg-muted/40 px-3 py-2 text-left font-mono text-sm break-all"
                    onClick={() => {
                      void navigator.clipboard.writeText(created.secret)
                      toast.success("Schlüssel kopiert.")
                    }}
                  >
                    {groups(created.secret)}
                    <CopyIcon
                      className="size-4 shrink-0 text-muted-foreground"
                      aria-hidden
                    />
                  </button>
                  <p className="text-muted-foreground">
                    {gateway.online
                      ? "Das Gateway bekommt den Zugang in wenigen Sekunden."
                      : "Das Gateway bekommt den Zugang, sobald es wieder verbunden ist."}
                  </p>
                </div>
              </div>
              <DialogFooter>
                <Button onClick={() => setCreated(null)}>Fertig</Button>
              </DialogFooter>
            </>
          ) : (
            <>
              <DialogHeader>
                <DialogTitle>Dashboard-Zugang für {gateway.name}</DialogTitle>
                <DialogDescription>
                  Das lokale Dashboard des Gateways hat kein eigenes Passwort.
                  Wer hier einen Zugang hat, meldet sich dort mit einem
                  Einmalcode an – auch wenn Manduo gerade nicht erreichbar ist.
                </DialogDescription>
              </DialogHeader>
              {keys === null ? (
                <div className="flex justify-center py-6">
                  <Spinner />
                </div>
              ) : (
                <DataTable
                  columns={["Zugang", "Erstellt", ""]}
                  empty="Noch kein Zugang. Ohne Zugang ist das Dashboard nur am Gateway-Rechner selbst erreichbar."
                  rowKeys={keys.map((k) => k.id)}
                  rows={keys.map((k) => [
                    <span key="label" className="flex items-center gap-2">
                      <KeyRoundIcon
                        className="size-4 text-muted-foreground"
                        aria-hidden
                      />
                      <span className="font-medium">{k.label}</span>
                    </span>,
                    <span key="created" className="text-xs">
                      {k.createdBy}
                      <span className="block text-muted-foreground">
                        {formatDateTime(k.createdAt)}
                      </span>
                    </span>,
                    <div key="actions" className="flex justify-end">
                      <ConfirmAction
                        size="sm"
                        variant="ghost"
                        pending={busy}
                        title={`Zugang „${k.label}“ entziehen?`}
                        confirm="Die Authenticator-App kann sich danach nicht mehr anmelden; eine offene Sitzung im Dashboard endet sofort."
                        onConfirm={async () => {
                          setBusy(true)
                          const res = await deleteDashboardKey(gateway.id, k.id)
                          setBusy(false)
                          if (!res.ok) {
                            toast.error(res.error)
                            return
                          }
                          toast.success("Zugang entzogen.")
                          await load()
                        }}
                      >
                        Entziehen
                      </ConfirmAction>
                    </div>,
                  ])}
                />
              )}
              {supported ? (
                <form
                  className="flex flex-wrap items-end gap-2"
                  onSubmit={async (event) => {
                    event.preventDefault()
                    setBusy(true)
                    const res = await createDashboardKey(
                      gateway.id,
                      label.trim()
                    )
                    setBusy(false)
                    if (!res.ok) {
                      toast.error(res.error)
                      return
                    }
                    setLabel("")
                    setCreated(res.data)
                    await load()
                  }}
                >
                  <div className="min-w-48 flex-1 space-y-1.5">
                    <Label htmlFor={`totp-label-${gateway.id}`}>
                      Bezeichnung
                    </Label>
                    <Input
                      id={`totp-label-${gateway.id}`}
                      value={label}
                      maxLength={80}
                      onChange={(e) => setLabel(e.target.value)}
                      placeholder="Ohne Angabe dein Name"
                    />
                  </div>
                  <Button type="submit" disabled={busy}>
                    {busy ? <Spinner /> : <PlusIcon aria-hidden />} Zugang
                    erzeugen
                  </Button>
                </form>
              ) : (
                <p className="rounded-lg border border-dashed px-3 py-2.5 text-sm text-muted-foreground">
                  {gateway.status === "pending"
                    ? "Verfügbar, sobald das Gateway gekoppelt und verbunden ist."
                    : "Gateway-Version zu alt: Bitte das Gateway aktualisieren, dann lassen sich hier Zugänge erzeugen."}
                </p>
              )}
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
