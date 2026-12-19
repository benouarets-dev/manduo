"use client"

import { BellRingIcon, PaperclipIcon, Trash2Icon } from "lucide-react"
import * as React from "react"
import { toast } from "sonner"

import { ConfirmAction } from "@/components/confirm-action"
import {
  deleteExpenseDunning,
  listExpenseDunnings,
} from "@/components/dashboard/actions"
import { NewTabHint } from "@/components/new-tab-hint"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { DunningCandidate, ExpenseDunning } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"

/** Was der Scan über eine Mahnung erkannt hat. */
export type DetectedDunning = {
  level: number
  dunningDate: string
  dueDate: string
  feeCents: number
  reference: string
}

const reasonLabel: Record<DunningCandidate["reasons"][number], string> = {
  reference: "Rechnungsnummer",
  vendor: "Lieferant",
  amount: "Betrag",
}

/**
 * Hinweis nach dem Scan einer Mahnung: passende offene Ausgabe wählen und die Mahnung dort
 * anhängen, statt eine doppelte Ausgabe zu erfassen.
 */
export function DunningMatchPanel({
  detected,
  candidates,
  loading,
  busy,
  onAssign,
  onDismiss,
}: {
  detected: DetectedDunning
  candidates: DunningCandidate[]
  loading: boolean
  busy: boolean
  onAssign: (expenseId: string) => void
  onDismiss: () => void
}) {
  const [choice, setChoice] = React.useState<string>("")
  const selected = choice || candidates[0]?.expense.id || ""
  const headingId = React.useId()
  return (
    <section
      aria-labelledby={headingId}
      className="mb-5 rounded-xl border border-warning/40 bg-warning-tint/40 p-4"
    >
      <h3
        id={headingId}
        className="flex items-center gap-2 text-sm font-semibold"
      >
        <BellRingIcon aria-hidden className="size-4 text-warning" />
        Das ist eine Mahnung
      </h3>
      <p className="mt-1 text-sm text-muted-foreground">
        {detected.level}. Mahnung
        {detected.reference && <> zu Rechnung {detected.reference}</>}
        {detected.dueDate && <>, neue Frist {formatDate(detected.dueDate)}</>}
        {detected.feeCents > 0 && (
          <>, Gebühren {formatCents(detected.feeCents)}</>
        )}
        . Ordne sie der ursprünglichen Ausgabe zu, damit sie nicht doppelt in
        der EÜR landet.
      </p>

      {loading ? (
        <p className="mt-3 text-sm text-muted-foreground" role="status">
          Suche passende Ausgabe …
        </p>
      ) : candidates.length === 0 ? (
        <p className="mt-3 text-sm" role="status">
          Keine passende Ausgabe gefunden. Du kannst die Mahnung als neue
          Ausgabe erfassen.
        </p>
      ) : (
        <fieldset className="mt-3 space-y-2">
          <legend className="sr-only">Zugehörige Ausgabe</legend>
          {candidates.map(({ expense, reasons }) => (
            <label
              key={expense.id}
              className="flex cursor-pointer items-start gap-3 rounded-lg border bg-background p-3 text-sm has-checked:border-primary has-checked:ring-1 has-checked:ring-primary"
            >
              <input
                type="radio"
                name="dunning-target"
                value={expense.id}
                checked={selected === expense.id}
                onChange={() => setChoice(expense.id)}
                className="mt-1 accent-primary"
              />
              <span className="min-w-0 flex-1">
                <span className="block truncate font-medium">
                  {expense.title}
                </span>
                <span className="block text-xs text-muted-foreground">
                  {[
                    expense.vendor,
                    expense.reference,
                    formatDate(expense.expenseDate),
                    expense.dueDate && `fällig ${formatDate(expense.dueDate)}`,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
                <span className="mt-1 flex flex-wrap gap-1">
                  {reasons.map((r) => (
                    <Badge key={r} variant="secondary">
                      {reasonLabel[r]} passt
                    </Badge>
                  ))}
                  {expense.status === "paid" && (
                    <Badge variant="warning">
                      Bereits bezahlt
                      {expense.paidOn
                        ? ` am ${formatDate(expense.paidOn)}`
                        : ""}
                    </Badge>
                  )}
                  {expense.dunningLevel > 0 && (
                    <Badge variant="outline">
                      {expense.dunningLevel}. Mahnung liegt vor
                    </Badge>
                  )}
                </span>
              </span>
              <span className="tabular-nums">
                {formatCents(expense.grossCents)}
              </span>
            </label>
          ))}
        </fieldset>
      )}

      <div className="mt-3 flex flex-wrap gap-2">
        {candidates.length > 0 && (
          <Button
            type="button"
            size="sm"
            disabled={!selected || busy}
            onClick={() => onAssign(selected)}
          >
            {busy ? "Wird zugeordnet …" : "Mahnung zuordnen"}
          </Button>
        )}
        <Button type="button" size="sm" variant="outline" onClick={onDismiss}>
          Als neue Ausgabe erfassen
        </Button>
      </div>
    </section>
  )
}

/** Eingegangene Mahnungen einer gespeicherten Ausgabe. */
export function DunningHistory({ expenseId }: { expenseId: string }) {
  const [items, setItems] = React.useState<ExpenseDunning[] | null>(null)
  const [busy, setBusy] = React.useState<string | null>(null)
  React.useEffect(() => {
    let active = true
    void listExpenseDunnings(expenseId).then((list) => {
      if (active) setItems(list)
    })
    return () => {
      active = false
    }
  }, [expenseId])

  if (!items || items.length === 0) return null

  async function remove(id: string) {
    setBusy(id)
    const res = await deleteExpenseDunning(expenseId, id)
    setBusy(null)
    if (res.error) {
      toast.error(res.error)
      return
    }
    setItems((prev) => prev?.filter((d) => d.id !== id) ?? null)
    toast.success("Mahnung entfernt.")
  }

  return (
    <section className="mb-5" aria-labelledby="studio-dunnings">
      <h3 id="studio-dunnings" className="mb-2 text-sm font-semibold">
        Mahnungen
      </h3>
      <ul className="divide-y rounded-lg border">
        {items.map((d) => (
          <li
            key={d.id}
            className="flex flex-wrap items-center gap-3 px-3 py-2.5 text-sm"
          >
            <div className="min-w-0 flex-1">
              <div className="font-medium">
                {d.level}. Mahnung vom {formatDate(d.dunningDate)}
              </div>
              <div className="text-xs text-muted-foreground">
                {[
                  d.dueDate && `neue Frist ${formatDate(d.dueDate)}`,
                  d.previousDueDate &&
                    `vorher ${formatDate(d.previousDueDate)}`,
                  d.feeCents > 0 &&
                    `Gebühren ${formatCents(d.feeCents)} als eigene Ausgabe`,
                ]
                  .filter(Boolean)
                  .join(" · ") || "Ohne neue Frist"}
              </div>
            </div>
            {d.hasFile && (
              <Button
                variant="ghost"
                size="sm"
                nativeButton={false}
                render={
                  <a
                    href={`/expenses/${encodeURIComponent(expenseId)}/dunnings/${encodeURIComponent(d.id)}`}
                    target="_blank"
                    rel="noreferrer"
                  />
                }
              >
                <PaperclipIcon aria-hidden />
                Öffnen
                <NewTabHint />
              </Button>
            )}
            <ConfirmAction
              size="sm"
              variant="ghost"
              title="Mahnung entfernen?"
              confirm="Die frühere Fälligkeit kommt zurück; eine noch offene Mahngebühr wird mit gelöscht."
              confirmLabel="Entfernen"
              pending={busy === d.id}
              onConfirm={() => void remove(d.id)}
            >
              <Trash2Icon aria-hidden />
              <span className="sr-only">
                Mahnung vom {formatDate(d.dunningDate)} entfernen
              </span>
            </ConfirmAction>
          </li>
        ))}
      </ul>
    </section>
  )
}
