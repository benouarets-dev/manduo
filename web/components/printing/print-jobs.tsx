"use client"

import {
  BanIcon,
  CheckIcon,
  ChevronDownIcon,
  FileDownIcon,
  HistoryIcon,
  MailCheckIcon,
  PrinterIcon,
  RotateCcwIcon,
  TriangleAlertIcon,
  Undo2Icon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { DataTable } from "@/components/data-table"
import {
  MailRowAction,
  MailRowActions,
} from "@/components/stalwart/mail-row-actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { ButtonGroup } from "@/components/ui/button-group"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import type { PrintJob } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"

import {
  cancelPrintJob,
  setPrintJobStatus,
  setPrintJobsStatus,
} from "./actions"

const attemptResults: Record<PrintJob["attempts"][number]["result"], string> = {
  failed: "Fehlgeschlagen",
  rejected: "Abgelehnt",
  rebooked: "Umgebucht",
}

/** Höchstzahl je Sammelaktion (wie in der API). */
const maxBatch = 50

export const jobStatus: Record<
  PrintJob["status"],
  {
    label: string
    variant: "outline" | "secondary" | "success" | "warning" | "destructive"
  }
> = {
  approval: { label: "Freigabe ausstehend", variant: "warning" },
  queued: { label: "In Warteschlange", variant: "outline" },
  printing: { label: "Wird gedruckt", variant: "warning" },
  printed: { label: "Gedruckt", variant: "secondary" },
  posted: { label: "Aufgegeben", variant: "success" },
  cancelled: { label: "Storniert", variant: "outline" },
  failed: { label: "Fehlgeschlagen", variant: "destructive" },
}

export function jobScope(job: PrintJob) {
  return [
    `${job.pages} ${job.pages === 1 ? "Seite" : "Seiten"}`,
    job.color ? "Farbe" : "s/w",
    job.duplex ? "beidseitig" : "einseitig",
  ].join(" · ")
}

const filters: [string, string][] = [
  ["", "Offen"],
  ["approval", "Freigabe beim Kunden"],
  ["queued", "Warteschlange"],
  ["printing", "Wird gedruckt"],
  ["printed", "Gedruckt"],
  ["posted", "Aufgegeben"],
  ["all", "Alle"],
]

/** Druckwarteschlange der Verwaltung. */
export function PrintJobs({
  jobs,
  filter,
}: {
  jobs: PrintJob[]
  filter: string
}) {
  const router = useRouter()
  const [failing, setFailing] = React.useState<PrintJob | null>(null)
  const [history, setHistory] = React.useState<PrintJob | null>(null)
  const [reason, setReason] = React.useState("")
  const [busy, setBusy] = React.useState(false)
  const visible = jobs.filter((job) =>
    filter === "all"
      ? true
      : filter
        ? job.status === filter
        : ["queued", "printing", "printed"].includes(job.status)
  )

  async function act(
    run: () => Promise<{ ok: boolean; error?: string }>,
    done: string
  ) {
    setBusy(true)
    const res = await run()
    setBusy(false)
    if (res.ok) {
      toast.success(done)
      router.refresh()
    } else toast.error(res.error)
  }

  return (
    <div className="space-y-4">
      <nav aria-label="Status" className="flex flex-wrap gap-2">
        {filters.map(([value, label]) => {
          const count =
            value === "all"
              ? jobs.length
              : jobs.filter((job) =>
                  value
                    ? job.status === value
                    : ["queued", "printing", "printed"].includes(job.status)
                ).length
          const active = filter === value
          return (
            <Button
              key={value || "open"}
              size="sm"
              variant={active ? "secondary" : "outline"}
              nativeButton={false}
              render={
                <Link
                  href={
                    value
                      ? `/print?tab=jobs&status=${value}`
                      : "/print?tab=jobs"
                  }
                  scroll={false}
                />
              }
            >
              {label}
              <span className="text-xs tabular-nums opacity-70">{count}</span>
            </Button>
          )
        })}
      </nav>
      <DataTable
        columns={[
          "Eingang",
          "Kunde",
          "Brief",
          "Umfang",
          "Versand",
          "Betrag",
          "Status",
          "",
        ]}
        numericColumns={[5]}
        empty="Keine Druckaufträge."
        rows={visible.map((job) => [
          <span key="d" className="text-xs whitespace-nowrap">
            {formatDateTime(job.createdAt)}
          </span>,
          job.customer,
          <div key="t" className="min-w-0">
            <p className="font-medium wrap-anywhere">{job.title}</p>
            <p className="text-xs whitespace-pre-line text-muted-foreground">
              {job.recipient.split("\n").slice(0, 2).join(", ")}
            </p>
          </div>,
          <span key="u" className="text-xs">
            {jobScope(job)}
          </span>,
          <span key="v" className="text-xs">
            {job.bookingName}
            <span className="block text-muted-foreground">
              {job.envelope} · {job.postalFormat}
              {job.service && ` · ${job.service}`}
            </span>
          </span>,
          formatCents(job.totalCents),
          <div key="s" className="space-y-1">
            {job.held ? (
              <Badge variant="destructive">Angehalten</Badge>
            ) : (
              <Badge variant={jobStatus[job.status].variant}>
                {jobStatus[job.status].label}
              </Badge>
            )}
            {job.statusNote && (
              <p className="text-xs text-muted-foreground">{job.statusNote}</p>
            )}
          </div>,
          <MailRowActions key="a" label={job.title}>
            {job.hasFile && (
              <>
                <MailRowAction
                  onClick={() =>
                    window.open(`/print/jobs/${job.id}/print`, "_blank")
                  }
                >
                  <PrinterIcon aria-hidden /> Druckdatei mit Trennseite
                </MailRowAction>
                <MailRowAction
                  onClick={() =>
                    window.open(`/print/jobs/${job.id}/file`, "_blank")
                  }
                >
                  <FileDownIcon aria-hidden /> Nur den Brief öffnen
                </MailRowAction>
              </>
            )}
            {job.held && (
              <MailRowAction
                onClick={() =>
                  act(
                    () => setPrintJobStatus(job.id, "queued"),
                    "Wieder freigegeben, das Gateway versucht es erneut."
                  )
                }
              >
                <RotateCcwIcon aria-hidden /> Wieder freigeben
              </MailRowAction>
            )}
            {job.status === "queued" && (
              <MailRowAction
                onClick={() =>
                  act(
                    () => setPrintJobStatus(job.id, "printing"),
                    "Druck gestartet."
                  )
                }
              >
                <PrinterIcon aria-hidden /> Druck starten
              </MailRowAction>
            )}
            {job.attempts.length > 0 && (
              <MailRowAction onClick={() => setHistory(job)}>
                <HistoryIcon aria-hidden /> Versuchsverlauf
              </MailRowAction>
            )}
            {job.status === "printing" && (
              <>
                <MailRowAction
                  onClick={() =>
                    act(
                      () => setPrintJobStatus(job.id, "printed"),
                      "Als gedruckt markiert."
                    )
                  }
                >
                  <CheckIcon aria-hidden /> Gedruckt
                </MailRowAction>
                <MailRowAction
                  onClick={() =>
                    act(
                      () => setPrintJobStatus(job.id, "queued"),
                      "Zurück in der Warteschlange."
                    )
                  }
                >
                  <Undo2Icon aria-hidden /> Zurück in die Warteschlange
                </MailRowAction>
              </>
            )}
            {job.status === "printed" && (
              <MailRowAction
                onClick={() =>
                  act(
                    () => setPrintJobStatus(job.id, "posted"),
                    "Als aufgegeben markiert."
                  )
                }
              >
                <MailCheckIcon aria-hidden /> Aufgegeben
              </MailRowAction>
            )}
            {["queued", "printing", "printed"].includes(job.status) && (
              <>
                <DropdownMenuSeparator />
                {job.canCancel && (
                  <MailRowAction
                    variant="destructive"
                    onClick={() =>
                      act(
                        () => cancelPrintJob(job.id),
                        "Storniert, Guthaben erstattet."
                      )
                    }
                  >
                    <BanIcon aria-hidden /> Stornieren
                  </MailRowAction>
                )}
                <MailRowAction
                  variant="destructive"
                  onClick={() => {
                    setReason("")
                    setFailing(job)
                  }}
                >
                  <TriangleAlertIcon aria-hidden /> Fehlgeschlagen …
                </MailRowAction>
              </>
            )}
          </MailRowActions>,
        ])}
      />

      <Dialog
        open={history !== null}
        onOpenChange={(open) => !open && setHistory(null)}
      >
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>Versuchsverlauf</DialogTitle>
            <DialogDescription>
              {history?.title}: gescheiterte und umgebuchte Druckversuche. Der
              nächste Versuch geht bevorzugt an einen anderen Drucker.
            </DialogDescription>
          </DialogHeader>
          <DataTable
            columns={["Zeitpunkt", "Gateway", "Drucker", "Ergebnis", "Meldung"]}
            empty="Keine Versuche."
            rows={(history?.attempts ?? []).map((at) => [
              <span key="t" className="text-xs whitespace-nowrap">
                {formatDateTime(at.createdAt)}
              </span>,
              at.gateway || "–",
              at.printer || "–",
              <Badge
                key="r"
                variant={at.result === "rebooked" ? "warning" : "destructive"}
              >
                {attemptResults[at.result]}
              </Badge>,
              <span key="n" className="text-xs text-muted-foreground">
                {at.note || "–"}
              </span>,
            ])}
          />
        </DialogContent>
      </Dialog>

      <Dialog
        open={failing !== null}
        onOpenChange={(open) => !open && setFailing(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Auftrag fehlgeschlagen</DialogTitle>
            <DialogDescription>
              Der Auftrag wird beendet und{" "}
              {failing ? formatCents(failing.totalCents) : ""} werden dem Kunden
              gutgeschrieben. Der Kunde sieht den Grund.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-1.5">
            <Label htmlFor="fail-reason">Grund</Label>
            <Textarea
              id="fail-reason"
              value={reason}
              maxLength={500}
              onChange={(e) => setReason(e.target.value)}
              placeholder="z. B. Datei nicht druckbar, Anschrift unvollständig"
            />
          </div>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setFailing(null)}>
              Abbrechen
            </Button>
            <Button
              variant="destructive"
              disabled={busy || !reason.trim()}
              onClick={async () => {
                if (!failing) return
                await act(
                  () => setPrintJobStatus(failing.id, "failed", reason.trim()),
                  "Als fehlgeschlagen markiert, Guthaben erstattet."
                )
                setFailing(null)
              }}
            >
              Fehlgeschlagen, erstatten
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

/** Sammelaktionen der Warteschlange für den Seitenkopf. */
export function PrintQueueActions({ jobs }: { jobs: PrintJob[] }) {
  const router = useRouter()
  const [busy, setBusy] = React.useState(false)

  async function act(
    run: () => Promise<{ ok: boolean; error?: string }>,
    done: string
  ) {
    setBusy(true)
    const res = await run()
    setBusy(false)
    if (res.ok) {
      toast.success(done)
      router.refresh()
    } else toast.error(res.error)
  }

  // Älteste zuerst, wie sie gedruckt werden.
  const queued = jobs
    .filter((job) => job.status === "queued" && job.hasFile)
    .sort((a, b) => a.createdAt.localeCompare(b.createdAt))
    .slice(0, maxBatch)
  const printed = jobs
    .filter((job) => job.status === "printed")
    .slice(0, maxBatch)

  async function printQueue() {
    // Fenster sofort öffnen, sonst blockiert der Browser es nach dem Warten.
    const tab = window.open("about:blank", "_blank")
    const ids = queued.map((job) => job.id)
    setBusy(true)
    const res = await setPrintJobsStatus(ids, "printing")
    setBusy(false)
    if (!res.ok) {
      tab?.close()
      toast.error(res.error)
      return
    }
    const query = new URLSearchParams()
    for (const id of ids) query.append("id", id)
    if (tab) tab.location.href = `/print/batch?${query}`
    toast.success(
      `${ids.length} ${ids.length === 1 ? "Auftrag" : "Aufträge"} zum Druck gestartet.`
    )
    router.refresh()
  }

  return (
    <ButtonGroup aria-label="Warteschlange">
      <Button disabled={busy || queued.length === 0} onClick={printQueue}>
        <PrinterIcon aria-hidden /> Warteschlange drucken
        {queued.length > 0 && (
          <span className="text-xs tabular-nums opacity-80">
            {queued.length}
          </span>
        )}
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              size="icon"
              className="w-8 border-l! border-primary-foreground/20"
              aria-label="Weitere Aktionen der Warteschlange"
            >
              <ChevronDownIcon aria-hidden />
            </Button>
          }
        />
        <DropdownMenuContent align="end" className="min-w-60">
          <DropdownMenuItem
            disabled={busy || queued.length === 0}
            onClick={printQueue}
          >
            <PrinterIcon aria-hidden /> Warteschlange drucken
            <span className="ml-auto text-xs text-muted-foreground tabular-nums">
              {queued.length}
            </span>
          </DropdownMenuItem>
          <DropdownMenuItem
            disabled={busy || printed.length === 0}
            onClick={() =>
              act(
                () =>
                  setPrintJobsStatus(
                    printed.map((job) => job.id),
                    "posted"
                  ),
                "Als aufgegeben markiert."
              )
            }
          >
            <MailCheckIcon aria-hidden /> Alle gedruckten aufgegeben
            <span className="ml-auto text-xs text-muted-foreground tabular-nums">
              {printed.length}
            </span>
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </ButtonGroup>
  )
}
