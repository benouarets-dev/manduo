"use client"

import { FieldScope } from "@/components/ui/field-scope"
import {
  BanIcon,
  CheckCircle2Icon,
  FileDownIcon,
  FileUpIcon,
  SendIcon,
  TriangleAlertIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { DataTable } from "@/components/data-table"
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
import { OptionSelect } from "@/components/ui/option-select"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import type { PrintJob, PrintQuote } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { formatCents } from "@/lib/money"

import { jobScope, jobStatus } from "./print-jobs"
import {
  cancelPortalPrintJob,
  createPrintJob,
  decidePrintJob,
  quotePortalPrint,
} from "./portal-actions"

const services: [string, string][] = [
  ["", "Normaler Brief"],
  ["einschreiben_einwurf", "Einschreiben Einwurf"],
  ["einschreiben", "Einschreiben"],
  ["einschreiben_rueckschein", "Einschreiben Rückschein"],
]

const MM = 72 / 25.4
/** Anschriftfeld DIN 5008 Form B, sichtbar im Fenster des DIN-lang-Umschlags (mm). */
const WINDOW = { left: 20, top: 45, width: 90, height: 45 }

type Inspection = {
  pages: number
  /** Textzeilen im Fensterbereich (ohne die kleine Rücksendeangabe). */
  windowLines: string[]
  /** Seite 1 als Bild für die Vorschau mit eingezeichnetem Fenster. */
  preview: string
}

/**
 * Liest das PDF im Browser: Seitenzahl (für die Preisanzeige; maßgeblich zählt der Server),
 * Text im Fensterbereich der ersten Seite und eine kleine Vorschau.
 */
async function inspectPDF(file: File): Promise<Inspection> {
  const { getDocument, GlobalWorkerOptions } = await import("pdfjs-dist")
  GlobalWorkerOptions.workerSrc = new URL(
    "pdfjs-dist/build/pdf.worker.min.mjs",
    import.meta.url
  ).toString()
  const task = getDocument({ data: await file.arrayBuffer(), useWasm: false })
  try {
    const pdf = await task.promise
    const page = await pdf.getPage(1)
    const base = page.getViewport({ scale: 1 })
    const x0 = WINDOW.left * MM
    const x1 = (WINDOW.left + WINDOW.width) * MM
    // PDF-Koordinaten zählen von unten.
    const y1 = base.height - WINDOW.top * MM
    const y0 = base.height - (WINDOW.top + WINDOW.height) * MM
    const content = await page.getTextContent()
    const rows = new Map<number, { x: number; text: string }[]>()
    for (const item of content.items) {
      if (!("str" in item) || !item.str.trim()) continue
      const [a, b, , , x, y] = item.transform as number[]
      const size = Math.hypot(a, b)
      // Rücksendeangabe ist klein gesetzt (meist 6–8 pt) und gehört nicht zur Anschrift.
      if (size < 8.5 || x < x0 - 2 || x > x1 || y < y0 || y > y1) continue
      const key = Math.round(y / 2) * 2
      const row = rows.get(key) ?? []
      row.push({ x, text: item.str })
      rows.set(key, row)
    }
    const windowLines = [...rows.entries()]
      .sort(([a], [b]) => b - a)
      .map(([, items]) =>
        items
          .sort((a, b) => a.x - b.x)
          .map((i) => i.text)
          .join(" ")
          .replace(/\s+/g, " ")
          .trim()
      )
      .filter(Boolean)
      .slice(0, 6)

    const viewport = page.getViewport({ scale: 240 / base.width })
    const canvas = document.createElement("canvas")
    canvas.width = Math.round(viewport.width)
    canvas.height = Math.round(viewport.height)
    await page.render({ canvas, viewport }).promise
    return {
      pages: pdf.numPages,
      windowLines,
      preview: canvas.toDataURL("image/png"),
    }
  } finally {
    void task.destroy().catch(() => {})
  }
}

/** Brief aufgeben: PDF wählen, Empfänger und Versand angeben, Preis bestätigen. */
export function NewPrintJob({ balanceCents }: { balanceCents: number }) {
  const router = useRouter()
  const [open, setOpen] = React.useState(false)
  const [file, setFile] = React.useState<File | null>(null)
  const [pages, setPages] = React.useState<number | null>(null)
  const [inspection, setInspection] = React.useState<Inspection | null>(null)
  const [title, setTitle] = React.useState("")
  const [recipient, setRecipient] = React.useState("")
  const [service, setService] = React.useState("")
  const [duplex, setDuplex] = React.useState(false)
  const [color, setColor] = React.useState(false)
  const [quote, setQuote] = React.useState<PrintQuote | null>(null)
  const [windowConfirmed, setWindowConfirmed] = React.useState(false)
  const [error, setError] = React.useState("")
  const [busy, setBusy] = React.useState(false)

  React.useEffect(() => {
    if (!pages) return
    let active = true
    void quotePortalPrint({ pages, duplex, color, service }).then((res) => {
      if (!active) return
      if (res.ok) {
        setQuote(res.data)
        setError("")
      } else {
        setQuote(null)
        setError(res.error)
      }
    })
    return () => {
      active = false
    }
  }, [pages, duplex, color, service])

  function reset() {
    setFile(null)
    setPages(null)
    setInspection(null)
    setTitle("")
    setRecipient("")
    setService("")
    setDuplex(false)
    setColor(false)
    setQuote(null)
    setError("")
    setWindowConfirmed(false)
  }

  async function choose(next: File | null) {
    setFile(next)
    setPages(null)
    setInspection(null)
    setQuote(null)
    setError("")
    if (!next) return
    if (!title) setTitle(next.name.replace(/\.pdf$/i, ""))
    try {
      const result = await inspectPDF(next)
      setInspection(result)
      setPages(result.pages)
      // Empfänger aus dem Fensterbereich übernehmen, solange nichts eingetragen ist.
      if (!recipient.trim() && result.windowLines.length >= 2) {
        setRecipient(result.windowLines.join("\n"))
      }
    } catch {
      setError("Das PDF lässt sich nicht lesen.")
    }
  }

  async function submit() {
    if (!file || !quote) return
    const form = new FormData()
    form.set("file", file)
    form.set("title", title)
    form.set("recipient", recipient)
    form.set("service", service)
    form.set("duplex", String(duplex))
    form.set("color", String(color))
    form.set("expectedTotalCents", String(quote.totalCents))
    setBusy(true)
    const res = await createPrintJob(form)
    setBusy(false)
    if (res.ok) {
      toast.success(
        res.data.status === "approval"
          ? "Brief aufgegeben. Er wartet auf Freigabe; der Betrag ist reserviert."
          : "Brief aufgegeben. Wir drucken und versenden ihn."
      )
      setOpen(false)
      reset()
      router.refresh()
    } else setError(res.error)
  }

  const lines = recipient.trim().split("\n").filter(Boolean).length
  const tooExpensive = quote !== null && quote.totalCents > balanceCents
  const windowOk =
    inspection !== null &&
    (inspection.windowLines.length >= 2 || windowConfirmed)

  return (
    <>
      <Button onClick={() => setOpen(true)}>
        <SendIcon aria-hidden /> Brief aufgeben
      </Button>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next)
          if (!next) reset()
        }}
      >
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>Brief aufgeben</DialogTitle>
            <DialogDescription>
              Lade ein PDF im Format DIN A4 hoch. Die Anschrift muss im
              Adressfeld stehen, damit sie im Fenster des Umschlags sichtbar
              ist.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="print-file">PDF</Label>
              <label
                htmlFor="print-file"
                className="flex cursor-pointer items-center gap-3 rounded-lg border border-dashed p-4 text-sm hover:bg-muted/40"
              >
                <FileUpIcon
                  className="size-5 text-muted-foreground"
                  aria-hidden
                />
                <span className="min-w-0 flex-1 truncate">
                  {file
                    ? `${file.name}${pages ? ` · ${pages} ${pages === 1 ? "Seite" : "Seiten"}` : ""}`
                    : "PDF auswählen …"}
                </span>
              </label>
              <input
                id="print-file"
                type="file"
                accept="application/pdf"
                className="sr-only"
                onChange={(e) => void choose(e.target.files?.[0] ?? null)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="print-title">Bezeichnung</Label>
              <Input
                id="print-title"
                value={title}
                maxLength={200}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="z. B. Kündigung Mietvertrag"
              />
            </div>
            {inspection && (
              <div className="flex gap-4 rounded-lg border p-3">
                <div className="relative w-[120px] shrink-0 overflow-hidden rounded border bg-white">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={inspection.preview}
                    alt="Seite 1 mit Umschlagfenster"
                    className="block w-full"
                  />
                  <span
                    aria-hidden
                    className="absolute border-2 border-dashed border-border bg-muted"
                    style={{
                      left: `${(WINDOW.left / 210) * 100}%`,
                      top: `${(WINDOW.top / 297) * 100}%`,
                      width: `${(WINDOW.width / 210) * 100}%`,
                      height: `${(WINDOW.height / 297) * 100}%`,
                    }}
                  />
                </div>
                <div className="min-w-0 space-y-1 text-sm">
                  {inspection.windowLines.length >= 2 ? (
                    <>
                      <p className="flex items-center gap-1.5 font-medium text-foreground dark:text-muted-foreground">
                        <CheckCircle2Icon className="size-4" aria-hidden />
                        Anschrift im Fenster erkannt
                      </p>
                      <p className="text-xs whitespace-pre-line text-muted-foreground">
                        {inspection.windowLines.join("\n")}
                      </p>
                    </>
                  ) : (
                    <>
                      <p className="flex items-center gap-1.5 font-medium text-foreground dark:text-muted-foreground">
                        <TriangleAlertIcon className="size-4" aria-hidden />
                        Keine Anschrift im Fenster gefunden
                      </p>
                      <p className="text-xs text-muted-foreground">
                        Die Anschrift muss im markierten Bereich stehen (DIN
                        5008, 45 mm von oben, 20 mm von links). Bei
                        eingescannten Briefen prüfe die Vorschau und bestätige
                        unten.
                      </p>
                      <label className="flex items-center gap-2 text-xs">
                        <input
                          type="checkbox"
                          checked={windowConfirmed}
                          onChange={(e) => setWindowConfirmed(e.target.checked)}
                        />
                        Die Anschrift steht im markierten Fenster.
                      </label>
                    </>
                  )}
                </div>
              </div>
            )}
            <div className="space-y-1.5">
              <Label htmlFor="print-recipient">Empfänger</Label>
              <Textarea
                id="print-recipient"
                rows={4}
                value={recipient}
                maxLength={500}
                onChange={(e) => setRecipient(e.target.value)}
                placeholder={"Erika Muster\nMusterweg 1\n12345 Musterstadt"}
              />
              <p className="text-xs text-muted-foreground">
                Für die Versandkontrolle; sie muss mit der Anschrift im PDF
                übereinstimmen.
              </p>
            </div>
            <div className="grid gap-4 sm:grid-cols-[1fr_auto_auto] sm:items-end">
              <FieldScope className="space-y-1.5">
                <Label>Versand</Label>
                <OptionSelect
                  className="w-full"
                  value={service}
                  onValueChange={setService}
                >
                  {services.map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </OptionSelect>
              </FieldScope>
              <div className="flex items-center gap-2 pb-2">
                <Switch
                  id="job-duplex"
                  checked={duplex}
                  onCheckedChange={setDuplex}
                />
                <Label htmlFor="job-duplex">Beidseitig</Label>
              </div>
              <div className="flex items-center gap-2 pb-2">
                <Switch
                  id="job-color"
                  checked={color}
                  onCheckedChange={setColor}
                />
                <Label htmlFor="job-color">Farbe</Label>
              </div>
            </div>
            {quote && (
              <div className="rounded-lg border bg-muted/30 p-3 text-sm">
                <p className="font-semibold">
                  {quote.invoiceName} · {formatCents(quote.totalCents)}
                </p>
                <p className="text-muted-foreground">{quote.invoiceText}</p>
                <p className="mt-1 text-xs text-muted-foreground">
                  Wird von deinem Druckguthaben ({formatCents(balanceCents)})
                  abgebucht.
                </p>
                {tooExpensive && (
                  <p className="mt-1 text-foreground dark:text-muted-foreground">
                    Dein Guthaben reicht nicht. Lade es auf dem Marktplatz auf.
                  </p>
                )}
              </div>
            )}
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setOpen(false)}>
              Abbrechen
            </Button>
            <Button
              disabled={
                busy || !quote || tooExpensive || lines < 2 || !windowOk
              }
              onClick={submit}
            >
              {busy
                ? "Wird aufgegeben …"
                : quote
                  ? `Kostenpflichtig aufgeben · ${formatCents(quote.totalCents)}`
                  : "Aufgeben"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

/** Meine Briefe: Status, PDF und Storno, solange noch nicht gedruckt wird. */
export function PortalJobs({
  jobs,
  canCancel,
}: {
  jobs: PrintJob[]
  canCancel: boolean
}) {
  const router = useRouter()
  const [busy, setBusy] = React.useState("")
  const [rejecting, setRejecting] = React.useState<PrintJob | null>(null)
  const [reason, setReason] = React.useState("")

  async function decide(job: PrintJob, approve: boolean, comment = "") {
    setBusy(job.id)
    const res = await decidePrintJob(job.id, approve, comment)
    setBusy("")
    if (res.ok) {
      toast.success(
        approve
          ? "Freigegeben. Der Brief geht in den Druck."
          : `Abgelehnt. ${formatCents(job.totalCents)} wurden erstattet.`
      )
      setRejecting(null)
      router.refresh()
    } else toast.error(res.error)
  }

  async function cancel(job: PrintJob) {
    setBusy(job.id)
    const res = await cancelPortalPrintJob(job.id)
    setBusy("")
    if (res.ok) {
      toast.success(
        `Storniert. ${formatCents(job.totalCents)} wurden erstattet.`
      )
      router.refresh()
    } else toast.error(res.error)
  }

  return (
    <>
      <Dialog
        open={rejecting !== null}
        onOpenChange={(o) => !o && setRejecting(null)}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Brief ablehnen</DialogTitle>
            <DialogDescription>
              {rejecting?.title} wird nicht gedruckt, der Betrag wird erstattet.
              Die anfragende Person sieht den Grund.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-1.5">
            <Label htmlFor="reject-reason">Grund</Label>
            <Textarea
              id="reject-reason"
              value={reason}
              maxLength={500}
              onChange={(e) => setReason(e.target.value)}
            />
          </div>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setRejecting(null)}>
              Abbrechen
            </Button>
            <Button
              variant="destructive"
              disabled={!reason.trim() || busy === rejecting?.id}
              onClick={() =>
                rejecting && decide(rejecting, false, reason.trim())
              }
            >
              Ablehnen
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <DataTable
        columns={["Datum", "Brief", "Umfang", "Betrag", "Status", ""]}
        numericColumns={[3]}
        empty="Noch keine Briefe aufgegeben."
        rows={jobs.map((job) => [
          <span key="d" className="text-xs whitespace-nowrap">
            {formatDateTime(job.createdAt)}
          </span>,
          <div key="t" className="min-w-0">
            <p className="font-medium wrap-anywhere">{job.title}</p>
            <p className="text-xs text-muted-foreground">
              {job.recipient.split("\n").slice(0, 2).join(", ")}
              {job.requestedBy && ` · von ${job.requestedBy}`}
              {job.requestedBy && ` · von ${job.requestedBy}`}
            </p>
          </div>,
          <span key="u" className="text-xs">
            {jobScope(job)}
            <span className="block text-muted-foreground">
              {job.bookingName}
            </span>
          </span>,
          formatCents(job.totalCents),
          <div key="s" className="space-y-1">
            <Badge variant={jobStatus[job.status].variant}>
              {jobStatus[job.status].label}
            </Badge>
            {job.statusNote && (
              <p className="text-xs text-muted-foreground">{job.statusNote}</p>
            )}
          </div>,
          <div key="a" className="flex justify-end gap-1">
            {job.hasFile && (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label="PDF öffnen (neuer Tab)"
                nativeButton={false}
                render={
                  <a
                    href={`/print/${job.id}/file`}
                    target="_blank"
                    rel="noreferrer"
                  />
                }
              >
                <FileDownIcon />
              </Button>
            )}
            {job.canDecide && (
              <>
                <Button
                  size="sm"
                  disabled={busy === job.id}
                  onClick={() => decide(job, true)}
                >
                  Freigeben
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy === job.id}
                  onClick={() => {
                    setReason("")
                    setRejecting(job)
                  }}
                >
                  Ablehnen
                </Button>
              </>
            )}
            {canCancel && job.canCancel && (
              <ConfirmAction
                size="sm"
                pending={busy === job.id}
                title={`„${job.title}“ stornieren?`}
                confirm={`Der Brief wird nicht gedruckt, ${formatCents(job.totalCents)} werden dem Guthaben erstattet.`}
                onConfirm={() => void cancel(job)}
              >
                <BanIcon aria-hidden /> Stornieren
              </ConfirmAction>
            )}
          </div>,
        ])}
      />
    </>
  )
}
