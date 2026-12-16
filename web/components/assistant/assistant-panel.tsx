"use client"

import { HistoryIcon, PlusIcon, SparklesIcon } from "lucide-react"
import Link from "next/link"
import { usePathname } from "next/navigation"
import { useEffect, useState, useTransition } from "react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import { Spinner } from "@/components/ui/spinner"

import {
  getAssistantSession,
  getAssistantStatus,
  listAssistantSessions,
  type AssistantStatus,
  type Detail,
  type Session,
} from "./actions"
import { SessionView } from "./session-view"
import { sessionStatus } from "./status"
import { UsageMeter } from "./usage-meter"

const storageKey = "manduo.assistant.session"

function remembered() {
  try {
    return window.localStorage.getItem(storageKey)
  } catch {
    return null
  }
}

function remember(id: string | null) {
  try {
    if (id) window.localStorage.setItem(storageKey, id)
    else window.localStorage.removeItem(storageKey)
  } catch {
    // Ohne Speicher startet das Panel einfach mit einem neuen Auftrag.
  }
}

/** Seitenpanel des KI-Assistenten, auf jeder Verwaltungsseite über die Kopfzeile erreichbar. */
export function AssistantPanel() {
  const [open, setOpen] = useState(false)
  const [status, setStatus] = useState<AssistantStatus | null>(null)
  const [detail, setDetail] = useState<Detail | null>(null)
  const [sessions, setSessions] = useState<Session[] | null>(null)
  const [view, setView] = useState<"session" | "list">("session")
  const [current, setCurrent] = useState<Session | null>(null)
  const [loading, startTransition] = useTransition()
  const pathname = usePathname()
  const [openedAt, setOpenedAt] = useState(pathname)
  // Ein Link aus dem Panel (etwa zum Entwurf) wechselt die Seite; dann schließt das Panel.
  if (open && openedAt !== pathname) {
    setOpenedAt(pathname)
    setOpen(false)
  }

  function load(id: string | null) {
    startTransition(async () => {
      const [st, current] = await Promise.all([
        getAssistantStatus(),
        id ? getAssistantSession(id) : Promise.resolve(null),
      ])
      if (st.ok) setStatus(st.data)
      if (current?.ok) setDetail(current.data)
      else {
        setDetail(null)
        if (id) remember(null)
      }
    })
  }

  useEffect(() => {
    if (open) load(remembered())
  }, [open])

  function showList() {
    setView("list")
    startTransition(async () => {
      const result = await listAssistantSessions()
      if (result.ok) setSessions(result.data)
    })
  }

  const ready = status?.available && status.active

  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        onClick={() => {
          setOpenedAt(pathname)
          setOpen(true)
        }}
        aria-label="KI-Assistent öffnen"
      >
        <SparklesIcon aria-hidden className="size-4" />
        <span className="hidden sm:inline">Assistent</span>
      </Button>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="flex flex-col gap-0 p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-lg">
          <SheetHeader className="border-b pr-12">
            <SheetTitle className="flex items-center gap-2">
              <SparklesIcon aria-hidden className="size-4" /> KI-Assistent
              {current && view === "session" && (
                <Badge variant={sessionStatus[current.status].variant}>
                  {sessionStatus[current.status].label}
                </Badge>
              )}
            </SheetTitle>
            <SheetDescription className="truncate">
              {view === "list"
                ? "Deine letzten Aufträge"
                : (current?.title ??
                  "Erledigt Aufgaben bis zum Entwurf. Festsetzen und Versenden bleiben bei dir.")}
            </SheetDescription>
            {ready && (
              <div className="flex flex-wrap gap-2 pt-1">
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    remember(null)
                    setDetail(null)
                    setCurrent(null)
                    setView("session")
                  }}
                >
                  <PlusIcon aria-hidden /> Neuer Auftrag
                </Button>
                <Button size="sm" variant="ghost" onClick={showList}>
                  <HistoryIcon aria-hidden /> Verlauf
                </Button>
              </div>
            )}
          </SheetHeader>

          {!status ? (
            <div className="flex flex-1 items-center justify-center">
              <Spinner />
            </div>
          ) : !status.available ? (
            <Gate
              title="KI-Dienst nicht angebunden"
              text="Der KI-Assistent ist auf dieser Installation noch nicht eingerichtet."
            />
          ) : !status.active ? (
            <Gate
              title={status.name}
              text={
                status.paymentPending
                  ? "Die Buchung ist eingegangen. Der Assistent wird freigeschaltet, sobald die Rechnung bezahlt ist."
                  : status.description
              }
              action={
                <Button
                  size="sm"
                  nativeButton={false}
                  render={<Link href="/settings?tab=subscription" />}
                  onClick={() => setOpen(false)}
                >
                  {status.paymentPending ? "Zum Abo" : "Im Abo hinzubuchen"}
                </Button>
              }
            />
          ) : view === "list" ? (
            <SessionList
              sessions={sessions}
              loading={loading}
              onOpen={(id) => {
                remember(id)
                setCurrent(null)
                setView("session")
                load(id)
              }}
            />
          ) : (
            <>
              <SessionView
                key={detail?.session.id ?? "new"}
                initial={detail}
                className="flex-1"
                onStarted={(id) => remember(id)}
                onSession={setCurrent}
              />
              <div className="border-t px-4 py-2">
                <UsageMeter status={status} compact />
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>
    </>
  )
}

function Gate({
  title,
  text,
  action,
}: {
  title: string
  text: string
  action?: React.ReactNode
}) {
  return (
    <div className="space-y-3 p-4 text-sm">
      <p className="font-medium">{title}</p>
      <p className="text-muted-foreground">{text}</p>
      {action}
    </div>
  )
}

const dateTime = new Intl.DateTimeFormat("de-DE", {
  dateStyle: "short",
  timeStyle: "short",
})

function SessionList({
  sessions,
  loading,
  onOpen,
}: {
  sessions: Session[] | null
  loading: boolean
  onOpen: (id: string) => void
}) {
  if (!sessions) {
    return (
      <div className="flex flex-1 items-center justify-center">
        {loading && <Spinner />}
      </div>
    )
  }
  if (sessions.length === 0) {
    return (
      <p className="p-4 text-sm text-muted-foreground">Noch keine Aufträge.</p>
    )
  }
  return (
    <ul className="flex-1 divide-y overflow-y-auto">
      {sessions.map((s) => (
        <li key={s.id}>
          <button
            type="button"
            className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm hover:bg-muted/50"
            onClick={() => onOpen(s.id)}
          >
            <span className="min-w-0 flex-1">
              <span className="block truncate font-medium">{s.title}</span>
              <span className="text-xs text-muted-foreground">
                {dateTime.format(new Date(s.updatedAt))}
              </span>
            </span>
            <Badge variant={sessionStatus[s.status].variant}>
              {sessionStatus[s.status].label}
            </Badge>
          </button>
        </li>
      ))}
      <li className="px-4 py-3">
        <Link
          href="/assistant"
          className="text-sm text-kumo-link hover:underline"
        >
          Alle Aufträge ansehen
        </Link>
      </li>
    </ul>
  )
}
