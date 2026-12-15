"use client"

import {
  ChevronLeftIcon,
  ChevronRightIcon,
  ClipboardCheckIcon,
  FileTextIcon,
  HistoryIcon,
  MailIcon,
  ReceiptTextIcon,
  PlusIcon,
  UserRoundIcon,
} from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { useId, useState, useTransition } from "react"
import { toast } from "sonner"

import {
  listOlderCustomerNotes,
  deleteCustomerNote,
} from "@/components/customers/crm-actions"
import { OptionSelect } from "@/components/option-select"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  ContactEntryDialog,
  contactTypes,
} from "@/components/customers/contact-entry-dialog"
import type { ContactPage, CustomerAnalytics } from "@/lib/api"

type Entry = CustomerAnalytics["timeline"][number]

const activityTypes = {
  ...contactTypes,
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

const recordPaths: Record<string, string> = {
  invoice: "/invoices",
  quote: "/quotes",
  order: "/orders",
  letter: "/letters",
}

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
  contacts,
  notesCursor,
  canWrite,
}: {
  customerId: string
  entries: Entry[]
  contacts: ContactPage
  notesCursor?: string
  canWrite: boolean
}) {
  const router = useRouter()
  const headingId = useId()
  const [editor, setEditor] = useState<{ entry?: Entry } | null>(null)
  const [filter, setFilter] = useState("all")
  const [page, setPage] = useState(0)
  const [older, setOlder] = useState<{
    items: Entry[]
    cursor: string | null
  } | null>(null)
  const [loadingOlder, startLoadingOlder] = useTransition()
  const cursor = older ? older.cursor : notesCursor
  const combined = older
    ? [
        ...entries,
        ...older.items.filter(
          ({ id }) => !entries.some((entry) => entry.id === id)
        ),
      ].sort(
        (a, b) =>
          Date.parse(b.createdAt) - Date.parse(a.createdAt) ||
          b.id.localeCompare(a.id)
      )
    : entries

  function loadOlder() {
    if (!cursor) return
    startLoadingOlder(async () => {
      const result = await listOlderCustomerNotes(customerId, cursor)
      if (!result.page) {
        toast.error(
          result.error || "Ältere Einträge konnten nicht geladen werden."
        )
        return
      }
      const { items, nextCursor } = result.page
      setOlder((previous) => ({
        cursor: nextCursor,
        items: [
          ...(previous?.items ?? []),
          ...items.map((note) => ({
            id: note.id,
            noteId: note.id,
            kind: note.kind,
            summary: note.body,
            actorName: note.authorName,
            subject: note.subject,
            contactId: note.contactId,
            contactName: note.contactName,
            occurredAt: note.occurredAt,
            createdAt: note.occurredAt ?? note.createdAt,
          })),
        ],
      }))
    })
  }

  const filtered =
    filter === "all"
      ? combined
      : combined.filter((entry) => entry.kind === filter)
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

  async function removeNote(id: string) {
    const result = await deleteCustomerNote(customerId, id)
    if (!result.ok) {
      toast.error(result.error)
      return
    }
    setOlder(null)
    toast.success("Eintrag gelöscht.")
    router.refresh()
  }

  return (
    <div className="space-y-6">
      {editor && (
        <ContactEntryDialog
          customerId={customerId}
          entry={editor.entry}
          contacts={contacts}
          close={() => setEditor(null)}
          saved={(kind) => {
            setOlder(null)
            if (filter !== "all") setFilter(kind)
            setPage(0)
            setEditor(null)
            router.refresh()
          }}
        />
      )}
      <section aria-labelledby={headingId} className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id={headingId} className="text-base font-semibold">
            Aktivitäten
          </h2>
          <div className="flex flex-wrap gap-2">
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
            {canWrite && (
              <Button size="sm" onClick={() => setEditor({})}>
                <PlusIcon aria-hidden /> Eintrag erfassen
              </Button>
            )}
          </div>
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
                const recordPath = recordPaths[entry.kind]
                const href =
                  recordPath && entry.objectId
                    ? `${recordPath}/${entry.objectId}`
                    : null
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
                      {entry.subject && (
                        <p className="text-sm font-medium wrap-anywhere">
                          {entry.subject}
                        </p>
                      )}
                      {entry.contactName && (
                        <p className="text-xs text-muted-foreground">
                          {entry.contactName}
                        </p>
                      )}
                      <p className="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">
                        {href ? (
                          <Link
                            href={href}
                            className="text-foreground underline-offset-4 hover:underline"
                          >
                            {entry.summary}
                          </Link>
                        ) : (
                          entry.summary
                        )}
                      </p>
                      {note && canWrite && (
                        <div className="-ml-1 flex flex-wrap gap-1">
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            onClick={() => setEditor({ entry })}
                          >
                            Bearbeiten
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            className="text-muted-foreground"
                            onClick={() => {
                              if (
                                window.confirm(
                                  "Eintrag aus der Kontakthistorie löschen?"
                                )
                              ) {
                                void removeNote(note)
                              }
                            }}
                          >
                            Löschen
                          </Button>
                        </div>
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
        {cursor &&
          (filter === "all" || Object.hasOwn(contactTypes, filter)) && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={loadingOlder}
              onClick={loadOlder}
            >
              {loadingOlder ? "Lade …" : "Ältere Kontakteinträge laden"}
            </Button>
          )}
      </section>
    </div>
  )
}
