"use client"

import { DownloadIcon, RotateCcwIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import { useState, useTransition } from "react"

import {
  confirmWithdrawal,
  prepareWithdrawal,
  type OrderWithdrawal,
} from "./actions"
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
import { Textarea } from "@/components/ui/textarea"
import { formatDateTime } from "@/lib/dates"

export function WithdrawalDialog({
  orderId,
  orderNumber,
  orderTitle,
}: {
  orderId: string
  orderNumber: string
  orderTitle: string
}) {
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState("")
  const [step, setStep] = useState<OrderWithdrawal | null>(null)
  const [receipt, setReceipt] = useState<OrderWithdrawal | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [pending, startTransition] = useTransition()

  function reset() {
    setReason("")
    setStep(null)
    setReceipt(null)
    setError(null)
  }

  function handlePrepare() {
    setError(null)
    startTransition(async () => {
      const res = await prepareWithdrawal(orderId, reason)
      if (res.error) {
        setError(res.error)
      } else if (res.data) {
        setStep(res.data)
      }
    })
  }

  function handleConfirm() {
    if (!step) return
    setError(null)
    startTransition(async () => {
      const res = await confirmWithdrawal(orderId, step.withdrawalId)
      if (res.error) {
        setError(res.error)
      } else if (res.data) {
        setReceipt(res.data)
        router.refresh()
      }
    })
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) reset()
      }}
    >
      <DialogTrigger
        render={
          <Button variant="outline" size="sm">
            <RotateCcwIcon aria-hidden className="size-3.5" />
            Vertrag widerrufen
          </Button>
        }
      />
      <DialogContent>
        {!step && !receipt && (
          <>
            <DialogHeader>
              <DialogTitle>Vertrag widerrufen (Schritt 1 von 2)</DialogTitle>
              <DialogDescription>
                Auftrag {orderNumber} · {orderTitle}. Im nächsten Schritt
                bestätigen Sie den Widerruf verbindlich gemäß § 356a BGB.
              </DialogDescription>
            </DialogHeader>
            <div className="flex flex-col gap-2">
              <label
                htmlFor={`withdrawal-reason-${orderId}`}
                className="text-sm font-medium"
              >
                Hinweis oder Grund (optional)
              </label>
              <Textarea
                id={`withdrawal-reason-${orderId}`}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                maxLength={1000}
                rows={3}
                placeholder="Eine Angabe von Gründen ist nicht erforderlich."
              />
              {error && <p className="text-sm text-destructive">{error}</p>}
            </div>
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => setOpen(false)}
                disabled={pending}
              >
                Abbrechen
              </Button>
              <Button onClick={handlePrepare} disabled={pending}>
                Weiter zur Bestätigung
              </Button>
            </DialogFooter>
          </>
        )}

        {step && !receipt && (
          <>
            <DialogHeader>
              <DialogTitle>Widerruf bestätigen (Schritt 2 von 2)</DialogTitle>
              <DialogDescription>
                Bitte prüfen Sie Ihre Angaben und bestätigen Sie den Widerruf
                verbindlich.
              </DialogDescription>
            </DialogHeader>
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 rounded-md border bg-muted/40 p-4 text-sm">
              <dt className="text-muted-foreground">Auftrag</dt>
              <dd className="font-medium">
                {step.orderNumber} · {step.orderTitle}
              </dd>
              <dt className="text-muted-foreground">Kunde</dt>
              <dd>{step.customerName}</dd>
              <dt className="text-muted-foreground">E-Mail</dt>
              <dd>{step.contactEmail || "–"}</dd>
              <dt className="text-muted-foreground">Widerrufsfrist bis</dt>
              <dd>{formatDateTime(step.withdrawalDeadline)}</dd>
              {step.reason && (
                <>
                  <dt className="text-muted-foreground">Hinweis</dt>
                  <dd>{step.reason}</dd>
                </>
              )}
            </dl>
            {error && <p className="text-sm text-destructive">{error}</p>}
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => setStep(null)}
                disabled={pending}
              >
                Zurück
              </Button>
              <Button
                variant="destructive"
                onClick={handleConfirm}
                disabled={pending}
              >
                Widerruf bestätigen
              </Button>
            </DialogFooter>
          </>
        )}

        {receipt && (
          <>
            <DialogHeader>
              <DialogTitle>Widerruf eingegangen</DialogTitle>
              <DialogDescription>
                Ihre Widerrufserklärung für Auftrag {receipt.orderNumber} wurde
                gespeichert (Eingangsbestätigung {receipt.receiptCode}).
              </DialogDescription>
            </DialogHeader>
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 rounded-md border bg-muted/40 p-4 text-sm">
              <dt className="text-muted-foreground">Bestätigungsnummer</dt>
              <dd className="font-mono font-medium">{receipt.receiptCode}</dd>
              <dt className="text-muted-foreground">Eingangszeitpunkt</dt>
              <dd>
                {receipt.confirmedAt ? formatDateTime(receipt.confirmedAt) : "–"}
              </dd>
            </dl>
            <DialogFooter>
              <Button
                variant="outline"
                nativeButton={false}
                render={
                  <a
                    href={`/orders/${orderId}/withdrawal/confirmation`}
                    download
                  />
                }
              >
                <DownloadIcon aria-hidden className="size-4" />
                Eingangsbestätigung (PDF)
              </Button>
              <Button onClick={() => setOpen(false)}>Schließen</Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
