"use client"

import { CalendarSyncIcon, CheckIcon, CopyIcon } from "lucide-react"
import { useActionState, useState } from "react"
import { toast } from "sonner"

import { rotateBookingFeed } from "@/components/booking/actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { BookingFeedStatus } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"

export function BookingFeedCard({
  status,
  writable,
}: {
  status: BookingFeedStatus
  writable: boolean
}) {
  const [state, action, pending] = useActionState(rotateBookingFeed, {})
  const [copied, setCopied] = useState(false)

  return (
    <div className="rounded-xl border bg-card p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <CalendarSyncIcon aria-hidden className="size-4 text-primary" />
            <h3 className="text-sm font-semibold">
              Persönlicher Kalender-Abo-Feed (.ics)
            </h3>
            <Badge variant={status.configured ? "success" : "outline"}>
              {status.configured ? "Aktiv" : "Noch nicht erzeugt"}
            </Badge>
          </div>
          <p className="text-xs text-muted-foreground">
            Abonniere alle bestätigten und ausstehenden Manduo-Termine direkt in
            Apple Kalender, Google Calendar oder Outlook.
            {status.createdAt
              ? ` Zuletzt rotiert: ${formatDateTime(status.createdAt)}.`
              : ""}
          </p>
        </div>
        {writable && (
          <form action={action}>
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={pending}
            >
              {status.configured
                ? "Abo-Link neu erzeugen"
                : "Abo-Link erzeugen"}
            </Button>
          </form>
        )}
      </div>

      {state.error && (
        <p className="mt-3 text-xs text-destructive">{state.error}</p>
      )}

      {state.feedPath && (
        <div className="mt-4 rounded-md border bg-muted/40 p-3">
          <p className="mb-1.5 text-xs font-medium">
            Geheimer Abo-Pfad (wird nur einmal angezeigt – jetzt in deiner
            Kalender-App abonnieren):
          </p>
          <div className="flex items-center gap-2">
            <code className="flex-1 overflow-x-auto rounded bg-background px-2.5 py-1.5 font-mono text-xs">
              {state.feedPath}
            </code>
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => {
                navigator.clipboard.writeText(state.feedPath ?? "").then(
                  () => {
                    setCopied(true)
                    setTimeout(() => setCopied(false), 2000)
                  },
                  () => toast.error("Kopieren nicht möglich.")
                )
              }}
            >
              {copied ? (
                <>
                  <CheckIcon aria-hidden className="size-3.5" />
                  Kopiert
                </>
              ) : (
                <>
                  <CopyIcon aria-hidden className="size-3.5" />
                  Kopieren
                </>
              )}
            </Button>
            <span role="status" className="sr-only">
              {copied ? "In die Zwischenablage kopiert" : ""}
            </span>
          </div>
        </div>
      )}
    </div>
  )
}
