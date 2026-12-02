"use client"

import { ClockIcon, SquareIcon } from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"

import { stopTimer } from "./actions"
import { ActionForm } from "@/components/action-form"
import { SelectField, TextAreaField } from "@/components/field"
import { IconTip } from "@/components/icon-tip"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import type { TimeEntry, TimerSnapshot } from "@/lib/api"
import { formatSeconds } from "@/lib/time"
import { cn } from "@/lib/utils"

function subscribeClock(onChange: () => void) {
  const timer = setInterval(onChange, 1000)
  window.addEventListener("focus", onChange)
  window.addEventListener("pageshow", onChange)
  document.addEventListener("visibilitychange", onChange)
  return () => {
    clearInterval(timer)
    window.removeEventListener("focus", onChange)
    window.removeEventListener("pageshow", onChange)
    document.removeEventListener("visibilitychange", onChange)
  }
}

type ClockSample = { serverNow: number; receivedAt: number }

function useElapsedSeconds(
  startedAt: string,
  serverNow?: number,
  sample?: ClockSample
) {
  const started = Date.parse(startedAt)
  const elapsedAt = (now: number) =>
    Math.max(0, Math.floor((now - started) / 1000))
  return React.useSyncExternalStore(
    subscribeClock,
    () =>
      elapsedAt(
        sample
          ? sample.serverNow + performance.now() - sample.receivedAt
          : Date.now()
      ),
    () => elapsedAt(serverNow ?? started)
  )
}

/** Live-Uhr für laufende Zeiteinträge in Listen. */
export function RunningClock({
  startedAt,
  serverNow,
  sample,
  className,
  label,
}: {
  startedAt: string
  serverNow?: number
  sample?: ClockSample
  className?: string
  label?: string
}) {
  const elapsed = useElapsedSeconds(startedAt, serverNow, sample)
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 font-mono tabular-nums",
        className
      )}
    >
      {label && <span className="sr-only">{label}</span>}
      <ClockIcon aria-hidden className="size-3.5 shrink-0" />
      {formatSeconds(elapsed)}
    </span>
  )
}

/** Hält das Overlay nach Tabwechseln und Änderungen in anderen Tabs mit der API synchron. */
export function RunningTimer({ initial }: { initial: TimerSnapshot }) {
  const router = useRouter()
  const [latest, setLatest] = React.useState<{
    initial: TimerSnapshot
    timer: TimerSnapshot
    sample: ClockSample
  }>()
  const current = latest?.initial === initial ? latest : undefined

  React.useEffect(() => {
    let inFlight: AbortController | undefined
    let stopped = false
    let entryId = initial.entry?.id

    async function sync() {
      if (stopped || inFlight || document.visibilityState === "hidden") return
      const request = new AbortController()
      inFlight = request
      try {
        const response = await fetch("/api/timer", {
          cache: "no-store",
          redirect: "error",
          signal: AbortSignal.any([
            request.signal,
            AbortSignal.timeout(12_000),
          ]),
        })
        if (!response.ok) return
        const timer: TimerSnapshot = await response.json()
        if (request.signal.aborted) return
        setLatest({
          initial,
          timer,
          sample: { serverNow: timer.serverNow, receivedAt: performance.now() },
        })
        if (entryId !== timer.entry?.id) {
          entryId = timer.entry?.id
          router.refresh()
        }
      } catch {
        // Die laufende Uhr bleibt bei kurzem Verbindungsverlust benutzbar.
      } finally {
        inFlight = undefined
      }
    }

    void sync()
    const interval = setInterval(sync, 20_000)
    window.addEventListener("focus", sync)
    window.addEventListener("pageshow", sync)
    document.addEventListener("visibilitychange", sync)
    return () => {
      stopped = true
      inFlight?.abort()
      clearInterval(interval)
      window.removeEventListener("focus", sync)
      window.removeEventListener("pageshow", sync)
      document.removeEventListener("visibilitychange", sync)
    }
  }, [initial, router])

  const timer = current?.timer ?? initial
  if (!timer.entry) return null
  return (
    <TimerOverlay
      key={timer.entry.id}
      entry={timer.entry}
      serverNow={timer.serverNow}
      sample={current?.sample}
    />
  )
}

function TimerOverlay({
  entry,
  serverNow,
  sample,
}: {
  entry: TimeEntry
  serverNow: number
  sample?: ClockSample
}) {
  const [open, setOpen] = React.useState(false)
  const defaultWorkMode = !entry.billable
    ? "non_billable"
    : entry.extraWork
      ? "extra"
      : "standard"
  return (
    <aside
      data-slot="running-timer"
      aria-label="Laufende Zeiterfassung"
      className="fixed right-(--floating-right) bottom-(--floating-bottom) z-30 flex h-12 max-w-[calc(100%-2rem)] items-center gap-2 rounded-xl border bg-card px-3 text-sm shadow-lg"
    >
      <Link
        href={`/projects/${entry.projectId}`}
        className="max-w-48 min-w-0 truncate font-medium text-kumo-link hover:underline"
      >
        {entry.project}
      </Link>
      {entry.extraWork && (
        <Badge variant="warning" className="shrink-0">
          Zusatzleistung
        </Badge>
      )}
      {!entry.billable && (
        <Badge variant="outline" className="shrink-0">
          Intern
        </Badge>
      )}
      <RunningClock
        startedAt={entry.startedAt}
        serverNow={serverNow}
        sample={sample}
        label="Laufende Zeit"
        className="shrink-0 rounded-full border border-kumo-warning/30 bg-kumo-warning-tint px-2.5 py-1 text-xs font-medium text-kumo-warning"
      />
      <Dialog open={open} onOpenChange={setOpen}>
        <IconTip label="Zeit stoppen">
          <DialogTrigger
            render={
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Zeit stoppen"
              />
            }
          >
            <SquareIcon aria-hidden />
          </DialogTrigger>
        </IconTip>
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Zeiterfassung beenden</DialogTitle>
            <DialogDescription className="flex items-center justify-between gap-2">
              <span className="truncate">{entry.project}</span>
              <RunningClock
                startedAt={entry.startedAt}
                serverNow={serverNow}
                sample={sample}
                className="shrink-0 text-foreground [&>svg]:text-muted-foreground"
              />
            </DialogDescription>
          </DialogHeader>
          <ActionForm
            key={entry.id}
            action={stopTimer.bind(null, entry.id)}
            submit="Timer beenden"
            onSuccess={() => setOpen(false)}
          >
            <TextAreaField
              name="description"
              label="Kommentar"
              placeholder="Was wurde gemacht?"
              maxLength={1000}
              defaultValue={entry.description}
            />
            <SelectField
              name="workMode"
              label="Abrechnung dieser Zeit"
              defaultValue={defaultWorkMode}
              hint="Zusatzleistungen werden zum Stundensatz berechnet und bei Projektabschluss als Rechnungsentwurf vorgeschlagen."
            >
              <option value="standard">Regulär / Im Projektumfang</option>
              <option value="extra">Zusatzleistung (Stundensatz)</option>
              <option value="non_billable">Nicht abrechenbar (intern)</option>
            </SelectField>
          </ActionForm>
        </DialogContent>
      </Dialog>
    </aside>
  )
}
