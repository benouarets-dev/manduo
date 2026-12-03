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
import { cn } from "cn"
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
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import type { PrintGateway, PrintGatewayPairing } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

import { DashboardAccess } from "./dashboard-access"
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
      <p className="max-w-2xl text-sm text-muted-foreground">
        Das Gateway läuft in deinem Netzwerk und verbindet sich nur ausgehend
        mit Manduo. Alle bereiten, passenden Drucker drucken parallel, auch über
        mehrere Gateways; scheitert ein Drucker, übernimmt ein anderer. Fällt
        ein Gateway 5 Minuten aus, übernimmt ein anderes seine Aufträge.
      </p>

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
                      <DetailTip
                        details={[
                          gw.hostname,
                          gw.version && `Version ${gw.version}`,
                          gw.status === "active" &&
                            `bis zu ${gw.maxParallelJobs} Aufträge parallel, ${gw.activeJobs} ${gw.activeJobs === 1 ? "läuft" : "laufen"}`,
                          gw.lastSeenAt &&
                            `zuletzt ${formatDateTime(gw.lastSeenAt)}`,
                        ]}
                      >
                        {gw.name}
                      </DetailTip>
                      {gw.status === "pending" ? (
                        <Badge variant="outline">Nicht gekoppelt</Badge>
                      ) : gw.online ? (
                        <Badge variant="success">Online</Badge>
                      ) : (
                        <Badge variant="destructive">Offline</Badge>
                      )}
                    </p>
                    {gw.status === "pending" && (
                      <p className="text-xs text-muted-foreground">
                        Wartet auf Kopplung
                      </p>
                    )}
                  </div>
                </div>
                <div className="flex flex-wrap gap-2">
                  <DashboardAccess gateway={gw} />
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
                              <DetailTip
                                details={[
                                  [
                                    pr.color ? "Farbe" : "s/w",
                                    pr.duplex && "Duplex",
                                  ]
                                    .filter(Boolean)
                                    .join(" · "),
                                  pr.uri,
                                ]}
                              >
                                {pr.name || pr.printerId}
                              </DetailTip>
                            </p>
                            {pr.stateMessage && (
                              <p className="truncate text-xs text-muted-foreground">
                                {pr.stateMessage}
                              </p>
                            )}
                          </div>
                        </div>
                        <div className="flex flex-wrap items-center gap-2">
                          <PrinterStats
                            printed={pr.printed30d}
                            failed={pr.failed30d}
                          />
                          <SupplyBars supplies={pr.supplies ?? {}} />
                          <Badge variant={state.variant}>{state.label}</Badge>
                          {pr.isDefault ? (
                            <Badge
                              variant="secondary"
                              title="Bevorzugt bei gleicher Auslastung; die übrigen bereiten Drucker drucken parallel mit."
                            >
                              <StarIcon aria-hidden /> Bevorzugt
                            </Badge>
                          ) : (
                            <Button
                              size="xs"
                              variant="outline"
                              disabled={busy}
                              onClick={() =>
                                run(
                                  () => setDefaultPrinter(gw.id, pr.printerId),
                                  "Drucker wird bei gleicher Auslastung bevorzugt."
                                )
                              }
                              title="Bekommt bei gleicher Auslastung den nächsten Auftrag."
                            >
                              Bevorzugen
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

      <PairingDialog
        pairing={pairing}
        apiOrigin={apiOrigin}
        onClose={() => setPairing(null)}
      />
    </div>
  )
}

/** Kopplungscode anzeigen; er gilt 15 Minuten und wird nur jetzt angezeigt. */
function PairingDialog({
  pairing,
  apiOrigin,
  onClose,
}: {
  pairing: PrintGatewayPairing | null
  apiOrigin: string
  onClose: () => void
}) {
  return (
    <Dialog open={pairing !== null} onOpenChange={(o) => !o && onClose()}>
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
              <CopyIcon className="size-4 text-muted-foreground" aria-hidden />
            </button>
            <p className="text-xs text-muted-foreground">
              Server-Adresse für das Gateway:{" "}
              <span className="font-mono">{apiOrigin}</span>
            </p>
          </div>
        )}
        <DialogFooter>
          <Button onClick={() => onClose()}>Fertig</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** „Gateway koppeln“ für den Seitenkopf: Name vergeben, danach den Kopplungscode zeigen. */
export function CreatePrintGateway({ apiOrigin }: { apiOrigin: string }) {
  const router = useRouter()
  const [creating, setCreating] = React.useState(false)
  const [name, setName] = React.useState("")
  const [pairing, setPairing] = React.useState<PrintGatewayPairing | null>(null)
  const [busy, setBusy] = React.useState(false)

  return (
    <>
      <Button onClick={() => setCreating(true)}>
        <PlusIcon aria-hidden /> Gateway koppeln
      </Button>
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
                setBusy(true)
                const res = await createPrintGateway(name.trim())
                setBusy(false)
                if (!res.ok) {
                  toast.error(res.error)
                  return
                }
                router.refresh()
                const data = res.data
                {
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

      <PairingDialog
        pairing={pairing}
        apiOrigin={apiOrigin}
        onClose={() => setPairing(null)}
      />
    </>
  )
}

/** Füllstandsfarben (IPP marker-names der Drucker, englisch). */
const supplyColors: Record<string, { label: string; color: string }> = {
  black: { label: "Schwarz", color: "#1f2937" },
  cyan: { label: "Cyan", color: "#06b6d4" },
  magenta: { label: "Magenta", color: "#d946ef" },
  yellow: { label: "Gelb", color: "#facc15" },
}
const supplyOrder = ["black", "cyan", "magenta", "yellow"]

/** Füllstände als Farbleisten; Name und Wert im Tooltip, fast leere (≤ 10 %) rot umrandet. */
function SupplyBars({ supplies }: { supplies: Record<string, number> }) {
  const entries = Object.entries(supplies)
    .filter(([, level]) => level >= 0)
    .sort(
      ([a], [b]) =>
        (supplyOrder.indexOf(a.toLowerCase()) + 1 || 99) -
          (supplyOrder.indexOf(b.toLowerCase()) + 1 || 99) || a.localeCompare(b)
    )
  if (entries.length === 0) return null
  return (
    <div className="flex items-center gap-2">
      {entries.map(([name, level]) => {
        const known = supplyColors[name.toLowerCase()]
        const label = `${known?.label ?? name}: ${level} %${level <= 10 ? " – fast leer" : ""}`
        return (
          <Tooltip key={name}>
            <TooltipTrigger
              render={
                <span
                  aria-label={label}
                  className={cn(
                    "block h-2 w-12 overflow-hidden rounded-full bg-muted",
                    level <= 10 && "ring-1 ring-destructive"
                  )}
                />
              }
            >
              <span
                className="block h-full rounded-full"
                style={{
                  width: `${Math.min(level, 100)}%`,
                  backgroundColor: known?.color ?? "var(--muted-foreground)",
                }}
              />
            </TooltipTrigger>
            <TooltipContent>{label}</TooltipContent>
          </Tooltip>
        )
      })}
    </div>
  )
}

/** Text mit Details im Tooltip (gepunktet unterstrichen). */
/** Zuverlässigkeit der letzten 30 Tage: gedruckte Aufträge und Fehlversuche. */
function PrinterStats({
  printed,
  failed,
}: {
  printed: number
  failed: number
}) {
  if (printed === 0 && failed === 0) return null
  const rate = Math.round((failed / (printed + failed)) * 100)
  return (
    <span className="text-xs text-muted-foreground tabular-nums">
      <DetailTip
        details={[
          "Letzte 30 Tage",
          `${printed} ${printed === 1 ? "Auftrag" : "Aufträge"} gedruckt`,
          `${failed} ${failed === 1 ? "Fehlversuch" : "Fehlversuche"}${failed > 0 ? ` (${rate} %)` : ""}`,
        ]}
      >
        {printed} gedruckt
        {failed > 0 && (
          <span className={rate >= 20 ? "text-destructive" : undefined}>
            {" "}
            · {failed} Fehler
          </span>
        )}
      </DetailTip>
    </span>
  )
}

function DetailTip({
  details,
  children,
}: {
  details: (string | false | null | undefined)[]
  children: React.ReactNode
}) {
  const lines = details.filter(Boolean) as string[]
  if (lines.length === 0) return <>{children}</>
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <span className="cursor-default underline decoration-muted-foreground/50 decoration-dotted underline-offset-4" />
        }
      >
        {children}
      </TooltipTrigger>
      <TooltipContent className="flex flex-col items-start">
        {lines.map((line) => (
          <span key={line}>{line}</span>
        ))}
      </TooltipContent>
    </Tooltip>
  )
}
