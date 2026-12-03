"use client"

import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { saveWebsiteMonitor } from "@/components/analytics/actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import type { WebsiteMonitor } from "@/lib/api"
import { formatDate, formatDateTime } from "@/lib/dates"

/** Erreichbarkeit als Badge, Details (Antwortzeit, SSL, letzte Prüfung) im Tooltip. */
export function MonitorBadge({ monitor }: { monitor?: WebsiteMonitor }) {
  if (!monitor || !monitor.enabled)
    return (
      <span className="text-xs text-muted-foreground">Nicht überwacht</span>
    )
  const badge =
    monitor.status === "up" ? (
      <Badge variant="success">Online</Badge>
    ) : monitor.status === "down" ? (
      <Badge variant="destructive">Offline</Badge>
    ) : (
      <Badge variant="secondary">Noch nicht geprüft</Badge>
    )
  const lines = [
    monitor.error,
    monitor.responseMs != null && `Antwortzeit ${monitor.responseMs} ms`,
    monitor.httpStatus != null && `HTTP ${monitor.httpStatus}`,
    monitor.sslExpiresAt &&
      `SSL gültig bis ${formatDate(monitor.sslExpiresAt)}`,
    monitor.checkedAt && `Geprüft ${formatDateTime(monitor.checkedAt)}`,
    monitor.changedAt &&
      `${monitor.status === "down" ? "Offline" : "Online"} seit ${formatDateTime(monitor.changedAt)}`,
  ].filter(Boolean) as string[]
  if (lines.length === 0) return badge
  return (
    <Tooltip>
      <TooltipTrigger render={<span className="cursor-default" />}>
        {badge}
      </TooltipTrigger>
      <TooltipContent className="flex flex-col items-start">
        {lines.map((l) => (
          <span key={l}>{l}</span>
        ))}
      </TooltipContent>
    </Tooltip>
  )
}

/** Überwachung (Erreichbarkeit, SSL) und Wochenbericht an Kunden einstellen. */
export function MonitorDialog({
  siteId,
  name,
  monitor,
  open,
  onOpenChange,
}: {
  siteId: string
  name: string
  monitor?: WebsiteMonitor
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const router = useRouter()
  const [enabled, setEnabled] = React.useState(monitor?.enabled ?? true)
  const [weekly, setWeekly] = React.useState(monitor?.weeklyReport ?? false)
  const [recipients, setRecipients] = React.useState(
    (monitor?.reportRecipients ?? []).join("\n")
  )
  const [busy, setBusy] = React.useState(false)

  async function save() {
    setBusy(true)
    const res = await saveWebsiteMonitor(siteId, {
      enabled,
      weeklyReport: weekly,
      reportRecipients: recipients
        .split(/[\s,;]+/)
        .map((r) => r.trim())
        .filter(Boolean),
    })
    setBusy(false)
    if (!res.ok) {
      toast.error(res.error || "Das hat nicht funktioniert.")
      return
    }
    toast.success("Einstellungen gespeichert.")
    onOpenChange(false)
    router.refresh()
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Überwachung und Bericht für {name}</DialogTitle>
          <DialogDescription>
            Manduo ruft die Website alle fünf Minuten auf und meldet Ausfälle
            sowie bald ablaufende SSL-Zertifikate in der Glocke.
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <label className="flex items-start justify-between gap-4">
            <span>
              <span className="block text-sm font-medium">
                Erreichbarkeit und SSL überwachen
              </span>
              <span className="block text-xs text-muted-foreground">
                Meldung nach zwei fehlgeschlagenen Prüfungen in Folge und 14
                Tage vor Ablauf des Zertifikats.
              </span>
            </span>
            <Switch
              checked={enabled}
              onCheckedChange={(v) => setEnabled(v === true)}
            />
          </label>
          <label className="flex items-start justify-between gap-4">
            <span>
              <span className="block text-sm font-medium">
                Wochenbericht per E-Mail
              </span>
              <span className="block text-xs text-muted-foreground">
                Montags ab 8 Uhr: Besucher, Seitenaufrufe, Absprungrate,
                meistbesuchte Seiten und Herkunft der Vorwoche.
              </span>
            </span>
            <Switch
              checked={weekly}
              onCheckedChange={(v) => setWeekly(v === true)}
            />
          </label>
          {weekly && (
            <div className="space-y-1.5">
              <Label htmlFor={`report-to-${siteId}`}>Empfänger</Label>
              <Textarea
                id={`report-to-${siteId}`}
                rows={3}
                value={recipients}
                onChange={(e) => setRecipients(e.target.value)}
                placeholder="kunde@example.de"
              />
              <p className="text-xs text-muted-foreground">
                Eine Adresse je Zeile, höchstens zehn. Versand über das
                allgemeine Outlook-Postfach.
              </p>
            </div>
          )}
        </div>
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Abbrechen
          </Button>
          <Button onClick={save} disabled={busy}>
            {busy && <Spinner />} Speichern
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
