"use client"

import {
  CopyIcon,
  KeyRoundIcon,
  PlusIcon,
  PrinterIcon,
  ServerIcon,
  StarIcon,
  Trash2Icon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { Badge } from "@/components/ui/badge"
import { ConfirmAction } from "@/components/confirm-action"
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
import type { PrintGateway, PrintGatewayPairing } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

import {
  createPrintGateway,
  newPrintGatewayCode,
  revokePrintGateway,
  setDefaultPrinter,
} from "./actions"

const printerStates: Record<
  string,
  { label: string; variant: "success" | "warning" | "destructive" | "outline" }
> = {
  idle: { label: "Bereit", variant: "success" },
  printing: { label: "Druckt", variant: "warning" },
  stopped: { label: "Angehalten", variant: "destructive" },
  offline: { label: "Offline", variant: "destructive" },
  unknown: { label: "Unbekannt", variant: "outline" },
}

/** Druck-Gateways koppeln, überwachen und sperren. */
export function PrintGateways({
  gateways,
  apiOrigin,
}: {
  gateways: PrintGateway[]
  apiOrigin: string
}) {
  const router = useRouter()
  const [creating, setCreating] = React.useState(false)
  const [name, setName] = React.useState("")
  const [pairing, setPairing] = React.useState<PrintGatewayPairing | null>(null)
  const [busy, setBusy] = React.useState(false)

  async function run<T>(
    action: () => Promise<{ ok: true; data: T } | { ok: false; error: string }>,
    done?: string
  ) {
    setBusy(true)
    const res = await action()
    setBusy(false)
    if (!res.ok) {
      toast.error(res.error)
      return null
    }
    if (done) toast.success(done)
    router.refresh()
    return res.data
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <p className="max-w-2xl text-sm text-muted-foreground">
          Das Gateway läuft in deinem Netzwerk, verbindet sich nur ausgehend mit
          Manduo und druckt die Aufträge samt Trennseite auf dem
          Standarddrucker.
        </p>
        <Button onClick={() => setCreating(true)}>
          <PlusIcon aria-hidden /> Gateway koppeln
        </Button>
      </div>

      {gateways.length === 0 ? (
        <div className="rounded-xl border border-dashed p-8 text-center text-sm text-muted-foreground">
          Noch kein Gateway gekoppelt. Bis dahin druckst du über die
          Warteschlange („Warteschlange drucken“).
        </div>
      ) : (
        <ul className="space-y-3">
          {gateways.map((gw) => (
            <li key={gw.id} className="rounded-xl border bg-card p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="flex items-center gap-3">
                  <ServerIcon
                    className="size-5 text-muted-foreground"
                    aria-hidden
                  />
                  <div>
                    <p className="flex items-center gap-2 font-semibold">
                      {gw.name}
                      {gw.status === "pending" ? (
                        <Badge variant="outline">Nicht gekoppelt</Badge>
                      ) : gw.online ? (
                        <Badge variant="success">Online</Badge>
                      ) : (
                        <Badge variant="destructive">Offline</Badge>
                      )}
                    </p>
                    <p className="text-xs text-muted-foreground">
                      {[
                        gw.hostname,
                        gw.version && `Version ${gw.version}`,
                        gw.lastSeenAt &&
                          `zuletzt ${formatDateTime(gw.lastSeenAt)}`,
                      ]
                        .filter(Boolean)
                        .join(" · ") || "Wartet auf Kopplung"}
                    </p>
                  </div>
                </div>
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={async () => {
                      const data = await run(() => newPrintGatewayCode(gw.id))
                      if (data) setPairing(data)
                    }}
                  >
                    <KeyRoundIcon aria-hidden /> Neuer Kopplungscode
                  </Button>
                  <ConfirmAction
                    size="sm"
                    variant="ghost"
                    pending={busy}
                    title={`„${gw.name}“ sperren?`}
                    confirm="Das Gateway wird sofort getrennt. Laufende Aufträge gehen zurück in die Warteschlange."
                    onConfirm={() =>
                      void run(
                        () => revokePrintGateway(gw.id),
                        "Gateway gesperrt."
                      )
                    }
                  >
                    <Trash2Icon aria-hidden /> Sperren
                  </ConfirmAction>
                </div>
              </div>
              {gw.printers.length > 0 && (
                <ul className="mt-3 divide-y rounded-lg border">
                  {gw.printers.map((pr) => {
                    const state =
                      printerStates[pr.state] ?? printerStates.unknown
                    return (
                      <li
                        key={pr.printerId}
                        className="flex flex-wrap items-center justify-between gap-3 px-3 py-2.5 text-sm"
                      >
                        <div className="flex min-w-0 items-center gap-2">
                          <PrinterIcon
                            className="size-4 shrink-0 text-muted-foreground"
                            aria-hidden
                          />
                          <div className="min-w-0">
                            <p className="font-medium">
                              {pr.name || pr.printerId}
                            </p>
                            <p className="truncate text-xs text-muted-foreground">
                              {[
                                pr.color ? "Farbe" : "s/w",
                                pr.duplex && "Duplex",
                                pr.uri,
                                pr.stateMessage,
                              ]
                                .filter(Boolean)
                                .join(" · ")}
                            </p>
                          </div>
                        </div>
                        <div className="flex flex-wrap items-center gap-2">
                          {Object.entries(pr.supplies).map(([k, v]) => (
                            <Badge
                              key={k}
                              variant={v <= 10 ? "destructive" : "outline"}
                            >
                              {k} {v} %
                            </Badge>
                          ))}
                          <Badge variant={state.variant}>{state.label}</Badge>
                          {pr.isDefault ? (
                            <Badge variant="secondary">
                              <StarIcon aria-hidden /> Standard
                            </Badge>
                          ) : (
                            <Button
                              size="xs"
                              variant="outline"
                              disabled={busy}
                              onClick={() =>
                                run(
                                  () => setDefaultPrinter(gw.id, pr.printerId),
                                  "Standarddrucker gesetzt."
                                )
                              }
                            >
                              Als Standard
                            </Button>
                          )}
                        </div>
                      </li>
                    )
                  })}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}

      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Gateway koppeln</DialogTitle>
            <DialogDescription>
              Gib dem Gateway einen Namen, zum Beispiel den Standort.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-1.5">
            <Label htmlFor="gw-name">Name</Label>
            <Input
              id="gw-name"
              value={name}
              maxLength={100}
              onChange={(e) => setName(e.target.value)}
              placeholder="Büro Gunzenhausen"
            />
          </div>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setCreating(false)}>
              Abbrechen
            </Button>
            <Button
              disabled={busy || !name.trim()}
              onClick={async () => {
                const data = await run(() => createPrintGateway(name.trim()))
                if (data) {
                  setCreating(false)
                  setName("")
                  setPairing(data)
                }
              }}
            >
              Kopplungscode erzeugen
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={pairing !== null}
        onOpenChange={(o) => !o && setPairing(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Kopplungscode für {pairing?.gateway.name}</DialogTitle>
            <DialogDescription>
              Gib den Code im Gateway ein. Er gilt bis{" "}
              {pairing ? formatDateTime(pairing.expiresAt) : ""} und wird nur
              jetzt angezeigt.
            </DialogDescription>
          </DialogHeader>
          {pairing && (
            <div className="space-y-4">
              <button
                type="button"
                className="flex w-full items-center justify-center gap-3 rounded-xl border bg-muted/40 py-5 font-mono text-3xl font-semibold tracking-widest"
                onClick={() => {
                  void navigator.clipboard.writeText(pairing.code)
                  toast.success("Code kopiert.")
                }}
              >
                {pairing.code}
                <CopyIcon
                  className="size-4 text-muted-foreground"
                  aria-hidden
                />
              </button>
              <p className="text-xs text-muted-foreground">
                Server-Adresse für das Gateway:{" "}
                <span className="font-mono">{apiOrigin}</span>
              </p>
            </div>
          )}
          <DialogFooter>
            <Button onClick={() => setPairing(null)}>Fertig</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
