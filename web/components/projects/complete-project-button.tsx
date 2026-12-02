"use client"

import { CheckCircle2Icon, FilePlus2Icon } from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"

import { createExtraWorkInvoiceDraft, setProjectStatus } from "./actions"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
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
import { Spinner } from "@/components/ui/spinner"
import type { Billing } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"
import { formatMinutes } from "@/lib/time"

function ExtraWorkSummary({ billing }: { billing: Billing }) {
  const openTimes = billing.extraTimeEntries.filter((e) => !e.invoiced)
  const openManual = billing.extraWork.filter((e) => !e.invoiceId)
  const rateCents = billing.rate.effective

  return (
    <div className="flex flex-col gap-3">
      <div className="grid grid-cols-2 gap-2 rounded-lg border bg-muted/30 p-3 text-sm sm:grid-cols-3">
        <div>
          <div className="text-xs text-muted-foreground">Offene Posten</div>
          <div className="font-semibold">{billing.openExtraCount}</div>
        </div>
        <div>
          <div className="text-xs text-muted-foreground">Zusatzzeit</div>
          <div className="font-semibold">
            {billing.openExtraMinutes > 0
              ? formatMinutes(billing.openExtraMinutes)
              : "–"}
          </div>
        </div>
        <div className="col-span-2 sm:col-span-1">
          <div className="text-xs text-muted-foreground">Geschätztes Netto</div>
          <div className="font-semibold">
            {formatCents(billing.openExtraNetCents)}
          </div>
        </div>
      </div>

      {openTimes.length > 0 && rateCents === null && (
        <Alert>
          <AlertTitle>Kein Stundensatz hinterlegt</AlertTitle>
          <AlertDescription>
            Die Zusatzzeiten werden mit 0,00 € in den Rechnungsentwurf
            übernommen und können dort direkt bepreist werden.
          </AlertDescription>
        </Alert>
      )}

      {openTimes.length > 0 && rateCents !== null && (
        <p className="text-xs text-muted-foreground">
          Berechnung der Zusatzzeiten mit dem gültigen Stundensatz von{" "}
          <span className="font-medium text-foreground">
            {formatCents(rateCents)} netto/Std.
          </span>{" "}
          (auf 15 Min. gerundet).
        </p>
      )}

      <div className="max-h-52 divide-y overflow-y-auto rounded-lg border text-sm">
        {openTimes.map((entry) => (
          <div
            key={entry.id}
            className="flex items-start justify-between gap-3 px-3 py-2"
          >
            <div className="min-w-0">
              <div className="truncate font-medium">
                {entry.task || entry.description || "Zusatzleistung"}
              </div>
              <div className="text-xs text-muted-foreground">
                {formatDate(entry.date)} · {entry.user}
                {entry.task && entry.description
                  ? ` · ${entry.description}`
                  : ""}
              </div>
            </div>
            <Badge variant="warning" className="shrink-0">
              {formatMinutes(entry.billableMinutes)}
            </Badge>
          </div>
        ))}
        {openManual.map((item) => (
          <div
            key={item.id}
            className="flex items-start justify-between gap-3 px-3 py-2"
          >
            <div className="min-w-0">
              <div className="truncate font-medium">{item.title}</div>
              <div className="line-clamp-1 text-xs text-muted-foreground">
                {item.description}
              </div>
            </div>
            <Badge variant="outline" className="shrink-0">
              {item.netCents !== null ? formatCents(item.netCents) : "0,00 €"}
            </Badge>
          </div>
        ))}
      </div>
    </div>
  )
}

export function CompleteProjectButton({
  projectId,
  projectTitle,
  billing,
  canCreateDraft,
}: {
  projectId: string
  projectTitle: string
  billing: Billing | null
  canCreateDraft: boolean
}) {
  const router = useRouter()
  const [open, setOpen] = React.useState(false)
  const [busy, setBusy] = React.useState<"complete" | "draft" | null>(null)
  const [error, setError] = React.useState<string | null>(null)

  const hasOpenExtras = Boolean(
    canCreateDraft && billing && billing.openExtraCount > 0
  )

  async function completeOnly() {
    setBusy("complete")
    setError(null)
    try {
      const res = await setProjectStatus(projectId, "complete")
      if (res.error) {
        setError(res.error)
        return
      }
      setOpen(false)
      router.refresh()
    } finally {
      setBusy(null)
    }
  }

  async function completeAndDraft() {
    setBusy("draft")
    setError(null)
    try {
      const res = await createExtraWorkInvoiceDraft(projectId, {
        completeProject: true,
      })
      if (!res.ok) {
        setError(res.error)
        return
      }
      setOpen(false)
      router.push(`/invoices?edit=${encodeURIComponent(res.invoiceId)}`)
    } finally {
      setBusy(null)
    }
  }

  return (
    <>
      <Button
        type="button"
        onClick={() => {
          setError(null)
          if (hasOpenExtras) {
            setOpen(true)
          } else {
            void completeOnly()
          }
        }}
        disabled={busy !== null}
      >
        {busy === "complete" ? <Spinner /> : <CheckCircle2Icon />}
        Abschließen
      </Button>

      {error && !open && (
        <span className="text-xs font-medium text-destructive">{error}</span>
      )}

      {hasOpenExtras && billing && (
        <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
          <DialogContent className="sm:max-w-lg">
            <DialogHeader>
              <DialogTitle>Projekt abschließen</DialogTitle>
              <DialogDescription>
                Für „{projectTitle}“ gibt es offene Zusatzleistungen. Sollen
                diese direkt als Rechnungsentwurf angelegt und geöffnet werden?
              </DialogDescription>
            </DialogHeader>

            <ExtraWorkSummary billing={billing} />

            {error && (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}

            <DialogFooter className="flex-col-reverse gap-2 sm:flex-row sm:justify-between">
              <Button
                type="button"
                variant="ghost"
                onClick={() => setOpen(false)}
                disabled={busy !== null}
              >
                Abbrechen
              </Button>
              <div className="flex flex-col-reverse gap-2 sm:flex-row">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => void completeOnly()}
                  disabled={busy !== null}
                >
                  {busy === "complete" && <Spinner />}
                  Nur abschließen
                </Button>
                <Button
                  type="button"
                  onClick={() => void completeAndDraft()}
                  disabled={busy !== null}
                >
                  {busy === "draft" ? <Spinner /> : <FilePlus2Icon />}
                  Abschließen &amp; Entwurf öffnen
                </Button>
              </div>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </>
  )
}

export function ExtraWorkDraftButton({
  projectId,
  projectTitle,
  billing,
}: {
  projectId: string
  projectTitle: string
  billing: Billing
}) {
  const router = useRouter()
  const [open, setOpen] = React.useState(false)
  const [busy, setBusy] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)

  if (billing.openExtraCount <= 0) return null

  async function handleCreate() {
    setBusy(true)
    setError(null)
    try {
      const res = await createExtraWorkInvoiceDraft(projectId, {
        completeProject: false,
      })
      if (!res.ok) {
        setError(res.error)
        return
      }
      setOpen(false)
      router.push(`/invoices?edit=${encodeURIComponent(res.invoiceId)}`)
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Button
        type="button"
        size="sm"
        onClick={() => {
          setError(null)
          setOpen(true)
        }}
      >
        <FilePlus2Icon />
        Rechnungsentwurf erstellen ({billing.openExtraCount})
      </Button>
      <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Rechnungsentwurf aus Zusatzleistungen</DialogTitle>
            <DialogDescription>
              Alle offenen Zusatzleistungen von „{projectTitle}“ werden in einen
              neuen Rechnungsentwurf übernommen und direkt zum Bearbeiten
              geöffnet.
            </DialogDescription>
          </DialogHeader>

          <ExtraWorkSummary billing={billing} />

          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setOpen(false)}
              disabled={busy}
            >
              Abbrechen
            </Button>
            <Button
              type="button"
              onClick={() => void handleCreate()}
              disabled={busy}
            >
              {busy ? <Spinner /> : <FilePlus2Icon />}
              Rechnungsentwurf öffnen
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
