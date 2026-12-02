"use client"

import {
  ChevronLeftIcon,
  ChevronRightIcon,
  ClipboardCheckIcon,
  FileTextIcon,
  HistoryIcon,
  MailIcon,
  MessageSquareIcon,
  ReceiptTextIcon,
  SendIcon,
  UserRoundIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import { useId, useState } from "react"
import { toast } from "sonner"

import {
  addCustomerNote,
  deleteCustomerNote,
} from "@/components/customers/crm-actions"
import { OptionSelect } from "@/components/option-select"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import type { CustomerAnalytics } from "@/lib/api"

type Entry = CustomerAnalytics["timeline"][number]

const activityTypes = {
  note: { label: "Notiz", filter: "Notizen", icon: MessageSquareIcon },
  invoice: { label: "Rechnung", filter: "Rechnungen", icon: ReceiptTextIcon },
  quote: { label: "Angebot", filter: "Angebote", icon: FileTextIcon },
  order: { label: "Auftrag", filter: "Aufträge", icon: ClipboardCheckIcon },
  letter: {
    label: "Geschäftsbrief",
    filter: "Geschäftsbriefe",
    icon: MailIcon,
  },
  customer: { label: "Stammdaten", filter: "Stammdaten", icon: UserRoundIcon },
} as const

const dayFormat = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "full",
  timeZone: "Europe/Berlin",
})
const timeFormat = new Intl.DateTimeFormat("de-DE", {
  timeStyle: "short",
  timeZone: "Europe/Berlin",
})
const pageSize = 8

export function CustomerActivity({
  customerId,
  entries,
  canWrite,
}: {
  customerId: string
  entries: Entry[]
  canWrite: boolean
}) {
  const router = useRouter()
  const noteId = useId()
  const headingId = useId()
  const [note, setNote] = useState("")
  const [saving, setSaving] = useState(false)
  const [filter, setFilter] = useState("all")
  const [page, setPage] = useState(0)

  const filtered =
    filter === "all"
      ? entries
      : entries.filter((entry) => entry.kind === filter)
  const pageCount = Math.ceil(filtered.length / pageSize)
  const activePage = Math.min(page, Math.max(0, pageCount - 1))
  const start = activePage * pageSize
  const groups = new Map<string, Entry[]>()
  for (const entry of filtered.slice(start, start + pageSize)) {
    const day = dayFormat.format(new Date(entry.createdAt))
    const events = groups.get(day)
    if (events) events.push(entry)
    else groups.set(day, [entry])
  }

  async function saveNote(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (saving || !note.trim()) return
    setSaving(true)
    try {
      const result = await addCustomerNote(customerId, note.trim())
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setNote("")
      setPage(0)
      if (filter !== "all") setFilter("note")
      toast.success("Notiz gespeichert.")
      router.refresh()
    } finally {
      setSaving(false)
    }
  }

  async function removeNote(id: string) {
    const result = await deleteCustomerNote(customerId, id)
    if (!result.ok) {
      toast.error(result.error)
      return
    }
    toast.success("Notiz gelöscht.")
    router.refresh()
  }

  return (
    <div className="space-y-6">
      {canWrite && (
        <form
          onSubmit={saveNote}
          className="rounded-xl border bg-muted/30 p-3.5 focus-within:border-ring/60 sm:p-4"
        >
          <label
            htmlFor={noteId}
            className="mb-2 flex items-center gap-2 text-sm font-semibold"
          >
            <MessageSquareIcon aria-hidden className="size-4 text-primary" />
            Interne Notiz
          </label>
          <Textarea
            id={noteId}
            rows={2}
            maxLength={5000}
            value={note}
            readOnly={saving}
            onChange={(event) => setNote(event.target.value)}
            placeholder="Notiz zum Kunden schreiben …"
            className="min-h-16 resize-y bg-background"
          />
          <div className="mt-3 flex flex-wrap items-center justify-end gap-2">
            {note && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={saving}
                onClick={() => setNote("")}
              >
                Verwerfen
              </Button>
            )}
            <Button type="submit" size="sm" disabled={!note.trim() || saving}>
              <SendIcon aria-hidden />
              {saving ? "Speichere …" : "Notiz speichern"}
            </Button>
          </div>
        </form>
      )}

      <section aria-labelledby={headingId} className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id={headingId} className="text-base font-semibold">
            Aktivitäten
          </h2>
          <OptionSelect
            aria-label="Aktivitäten filtern"
            className="w-auto min-w-36"
            value={filter}
            onValueChange={(value) => {
              setFilter(value)
              setPage(0)
            }}
          >
            <option value="all">Alle Aktivitäten</option>
            {Object.entries(activityTypes).map(([kind, type]) => (
              <option key={kind} value={kind}>
                {type.filter}
              </option>
            ))}
          </OptionSelect>
        </div>

        {groups.size === 0 && (
          <div className="flex flex-col items-center gap-2 rounded-xl border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
            <HistoryIcon aria-hidden className="size-5" />
            {filter === "all"
              ? "Für diesen Kunden gibt es noch keine Aktivitäten."
              : "Keine Aktivitäten für diesen Filter."}
          </div>
        )}

        {[...groups].map(([day, events]) => (
          <div key={day}>
            <h3 className="mb-2 text-xs font-medium text-muted-foreground">
              {day}
            </h3>
            <ol className="relative space-y-1 before:absolute before:inset-y-4 before:left-3.5 before:border-l">
              {events.map((entry) => {
                const type =
                  activityTypes[entry.kind as keyof typeof activityTypes] ??
                  activityTypes.customer
                const Icon = type.icon
                const note = entry.noteId
                return (
                  <li
                    key={`${entry.kind}-${entry.id}`}
                    className="relative flex items-start gap-3 py-2"
                  >
                    <span className="flex size-7 shrink-0 items-center justify-center rounded-full border bg-card text-muted-foreground">
                      <Icon aria-hidden className="size-3.5" />
                    </span>
                    <div className="min-w-0 flex-1 space-y-1 pt-0.5">
                      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                        <span className="text-sm font-medium wrap-anywhere">
                          {entry.actorName}
                        </span>
                        <Badge variant={note ? "secondary" : "outline"}>
                          {type.label}
                        </Badge>
                        {entry.kind !== "invoice" && (
                          <time
                            dateTime={entry.createdAt}
                            className="ml-auto text-xs whitespace-nowrap text-muted-foreground tabular-nums"
                          >
                            {timeFormat.format(new Date(entry.createdAt))}
                          </time>
                        )}
                      </div>
                      <p className="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">
                        {entry.summary}
                      </p>
                      {note && canWrite && (
                        <Button
                          type="button"
                          variant="ghost"
                          size="xs"
                          className="-ml-1 text-muted-foreground"
                          onClick={() => removeNote(note)}
                        >
                          Notiz löschen
                        </Button>
                      )}
                    </div>
                  </li>
                )
              })}
            </ol>
          </div>
        ))}

        {pageCount > 1 && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-xs text-muted-foreground">
            <span className="tabular-nums">
              {start + 1}–{Math.min(start + pageSize, filtered.length)} von{" "}
              {filtered.length} Aktivitäten
            </span>
            <div className="flex gap-1">
              <Button
                type="button"
                variant="outline"
                size="icon-sm"
                aria-label="Vorherige Aktivitäten"
                disabled={activePage === 0}
                onClick={() => setPage(activePage - 1)}
              >
                <ChevronLeftIcon aria-hidden />
              </Button>
              <Button
                type="button"
                variant="outline"
                size="icon-sm"
                aria-label="Weitere Aktivitäten"
                disabled={activePage >= pageCount - 1}
                onClick={() => setPage(activePage + 1)}
              >
                <ChevronRightIcon aria-hidden />
              </Button>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
