"use client"

import { RotateCcwIcon, SquareIcon } from "lucide-react"
import { useState, useTransition } from "react"
import { toast } from "sonner"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import type { Schemas } from "@/lib/api"

import {
  cancelAutomationRun,
  getAutomationRun,
  retryAutomationRun,
} from "./actions"
import { runStatus, sourceLabels } from "./model"

type Run = Schemas["AutomationRun"]

const dateTime = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "short",
  timeStyle: "medium",
})

const logStatus: Record<string, string> = {
  succeeded: "Erfolgreich",
  failed: "Fehler",
  retry: "Wird wiederholt",
  waiting: "Wartet",
  stopped: "Beendet",
  filtered: "Gefiltert",
}

function format(value?: string | null) {
  return value ? dateTime.format(new Date(value)) : "–"
}

function StatusBadge({ status }: { status: Run["status"] }) {
  const s = runStatus[status]
  return <Badge variant={s.variant}>{s.label}</Badge>
}

function JSONBlock({ value }: { value: unknown }) {
  return (
    <pre className="max-h-72 overflow-auto rounded-md bg-muted p-3 font-mono text-xs break-all whitespace-pre-wrap">
      {JSON.stringify(value, null, 2)}
    </pre>
  )
}

export function RunsPanel({ flow, runs }: { flow: string; runs: Run[] }) {
  const [detail, setDetail] = useState<Run | null>(null)
  const [pending, startTransition] = useTransition()

  function open(id: string) {
    startTransition(async () => {
      const result = await getAutomationRun(id)
      if (result.ok) setDetail(result.data)
      else toast.error(result.error)
    })
  }

  function act(kind: "retry" | "cancel", id: string) {
    startTransition(async () => {
      const result =
        kind === "retry"
          ? await retryAutomationRun(flow, id)
          : await cancelAutomationRun(flow, id)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      toast.success(
        kind === "retry" ? "Lauf neu gestartet." : "Lauf abgebrochen."
      )
      setDetail(kind === "cancel" ? result.data : null)
    })
  }

  return (
    <section aria-labelledby="runs" className="space-y-3">
      <h2 id="runs" className="text-sm font-semibold">
        Letzte Läufe
      </h2>
      {runs.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Noch keine Läufe. Aktiviere den Flow oder starte einen Testlauf.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-lg border">
          <table className="w-full text-sm">
            <thead className="bg-muted/50 text-left text-xs text-muted-foreground">
              <tr>
                <th className="px-3 py-2 font-medium">Gestartet</th>
                <th className="px-3 py-2 font-medium">Status</th>
                <th className="px-3 py-2 font-medium">Auslöser</th>
                <th className="px-3 py-2 font-medium">Meldung</th>
              </tr>
            </thead>
            <tbody>
              {runs.map((run) => (
                <tr key={run.id} className="border-t">
                  <td className="px-3 py-2 whitespace-nowrap">
                    <button
                      type="button"
                      className="text-kumo-link underline-offset-4 hover:underline disabled:opacity-50"
                      disabled={pending}
                      onClick={() => open(run.id)}
                    >
                      {format(run.createdAt)}
                    </button>
                  </td>
                  <td className="px-3 py-2">
                    <StatusBadge status={run.status} />
                  </td>
                  <td className="px-3 py-2 text-muted-foreground">
                    {sourceLabels[run.source] ?? run.source}
                    {run.depth > 1 && ` · Kette ${run.depth}`}
                  </td>
                  <td className="max-w-md truncate px-3 py-2 text-muted-foreground">
                    {run.error ??
                      (run.status === "waiting" && run.nextAttemptAt
                        ? `weiter ab ${format(run.nextAttemptAt)}`
                        : "")}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <Sheet open={!!detail} onOpenChange={(o) => !o && setDetail(null)}>
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          {detail && (
            <>
              <SheetHeader>
                <SheetTitle className="flex items-center gap-2">
                  Lauf <StatusBadge status={detail.status} />
                </SheetTitle>
                <SheetDescription>
                  {sourceLabels[detail.source] ?? detail.source} ·{" "}
                  {format(detail.createdAt)} · Version {detail.flowVersion}
                </SheetDescription>
              </SheetHeader>
              <div className="space-y-5 px-4 pb-6">
                {detail.error && (
                  <p role="alert" className="text-sm text-destructive">
                    {detail.error}
                  </p>
                )}
                <div className="flex gap-2">
                  {(detail.status === "failed" ||
                    detail.status === "cancelled") && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={pending}
                      onClick={() => act("retry", detail.id)}
                    >
                      <RotateCcwIcon aria-hidden /> Erneut ausführen
                    </Button>
                  )}
                  {["pending", "running", "waiting"].includes(
                    detail.status
                  ) && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={pending}
                      onClick={() => act("cancel", detail.id)}
                    >
                      <SquareIcon aria-hidden /> Abbrechen
                    </Button>
                  )}
                </div>

                <div className="space-y-2">
                  <h3 className="text-sm font-semibold">Protokoll</h3>
                  {(detail.state?.log ?? []).length === 0 ? (
                    <p className="text-sm text-muted-foreground">
                      Noch keine Schritte ausgeführt.
                    </p>
                  ) : (
                    <ol className="space-y-2">
                      {detail.state!.log.map((entry, i) => {
                        const result = detail.state?.steps?.[entry.stepId]
                        return (
                          <li key={i} className="rounded-md border p-3 text-sm">
                            <div className="flex flex-wrap items-center gap-2">
                              <code className="text-xs">{entry.stepId}</code>
                              <span className="text-muted-foreground">
                                {entry.type}
                              </span>
                              <Badge
                                variant={
                                  entry.status === "failed"
                                    ? "destructive"
                                    : entry.status === "retry" ||
                                        entry.status === "waiting"
                                      ? "warning"
                                      : "success"
                                }
                              >
                                {logStatus[entry.status] ?? entry.status}
                              </Badge>
                              <span className="ml-auto text-xs text-muted-foreground">
                                Versuch {entry.attempt} · {entry.durationMs} ms
                              </span>
                            </div>
                            {entry.error && (
                              <p className="mt-1 text-destructive">
                                {entry.error}
                              </p>
                            )}
                            {result?.output !== undefined &&
                              entry.status !== "retry" && (
                                <details className="mt-2">
                                  <summary className="cursor-pointer text-xs text-muted-foreground">
                                    Ergebnis
                                  </summary>
                                  <JSONBlock value={result.output} />
                                </details>
                              )}
                          </li>
                        )
                      })}
                    </ol>
                  )}
                </div>

                {detail.state?.vars &&
                  Object.keys(detail.state.vars).length > 0 && (
                    <div className="space-y-2">
                      <h3 className="text-sm font-semibold">Variablen</h3>
                      <JSONBlock value={detail.state.vars} />
                    </div>
                  )}
                <div className="space-y-2">
                  <h3 className="text-sm font-semibold">Eingabe (trigger)</h3>
                  <JSONBlock value={detail.state?.input ?? detail.input} />
                </div>
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>
    </section>
  )
}
