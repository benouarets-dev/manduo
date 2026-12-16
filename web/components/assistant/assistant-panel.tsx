"use client"

import { HistoryIcon, PlusIcon, SparklesIcon } from "lucide-react"
import Link from "next/link"
import { usePathname } from "next/navigation"
import { useEffect, useState, useTransition } from "react"

import { Button } from "@/components/ui/button"
import { cn } from "cn"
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
        <SheetContent className="flex flex-col gap-0 p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-md">
          <SheetHeader className="flex h-14 flex-row items-center gap-2 space-y-0 px-5 pr-14">
            <div className="min-w-0 flex-1">
              <SheetTitle className="flex items-center gap-2 text-sm font-medium">
                {view === "list" ? "Verlauf" : "Assistent"}
                {current && view === "session" && (
                  <span className="flex items-center gap-1.5 text-[12px] font-normal text-muted-foreground">
                    <span
                      aria-hidden
                      className={cn(
                        "size-1.5 rounded-full",
                        sessionStatus[current.status].dot
                      )}
                    />
                    {sessionStatus[current.status].label}
                  </span>
                )}
              </SheetTitle>
              <SheetDescription className="sr-only">
                {current?.title ??
                  "Erledigt Aufgaben bis zum Entwurf. Festsetzen und Versenden bleiben bei dir."}
              </SheetDescription>
            </div>
            {ready && (
              <div className="flex items-center gap-0.5">
                <IconButton
                  label="Neuer Auftrag"
                  onClick={() => {
                    remember(null)
                    setDetail(null)
                    setCurrent(null)
                    setView("session")
                  }}
                >
                  <PlusIcon aria-hidden className="size-4" />
                </IconButton>
                <IconButton
                  label="Verlauf"
                  pressed={view === "list"}
                  onClick={() =>
                    view === "list" ? setView("session") : showList()
                  }
                >
                  <HistoryIcon aria-hidden className="size-4" />
                </IconButton>
              </div>
            )}
          </SheetHeader>

          {!status ? (
            <div className="flex flex-1 items-center justify-center">
              <Spinner />
            </div>
          ) : !status.available ? (
            <Gate
              title="Noch nicht eingerichtet"
              text="Auf dieser Installation ist kein KI-Dienst angebunden."
            />
          ) : !status.active ? (
            <Gate
              title={
                status.paymentPending
                  ? "Gleich startklar"
                  : "Assistent hinzubuchen"
              }
              text={
                status.paymentPending
                  ? "Die Buchung ist eingegangen. Der Assistent wird freigeschaltet, sobald die Rechnung bezahlt ist."
                  : status.description
              }
              action={
                <Link
                  href="/settings?tab=subscription"
                  onClick={() => setOpen(false)}
                  className="inline-flex h-8 items-center gap-1.5 rounded-full bg-foreground px-4 text-[13px] font-medium text-background focus-visible:ring-3 focus-visible:ring-ring/40 focus-visible:outline-none"
                >
                  {status.paymentPending ? "Zum Abo" : "Im Abo hinzubuchen"}
                </Link>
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
            <SessionView
              key={detail?.session.id ?? "new"}
              initial={detail}
              className="flex-1"
              onStarted={(id) => remember(id)}
              onSession={setCurrent}
              footnote={
                <span className="flex items-center justify-between gap-2">
                  <span>
                    Entwürfe ja · Festsetzen und Versenden bleiben bei dir
                  </span>
                  <span className="tabular-nums">
                    {Math.min(
                      100,
                      Math.round(
                        (status.tokensUsed / Math.max(1, status.tokenLimit)) *
                          100
                      )
                    )}{" "}
                    % genutzt
                  </span>
                </span>
              }
            />
          )}
        </SheetContent>
      </Sheet>
    </>
  )
}

function IconButton({
  label,
  pressed,
  onClick,
  children,
}: {
  label: string
  pressed?: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-pressed={pressed}
      onClick={onClick}
      className="flex size-8 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none aria-pressed:bg-muted aria-pressed:text-foreground"
    >
      {children}
    </button>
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
    <div className="flex flex-1 flex-col justify-end gap-3 px-5 pb-8">
      <h2 className="text-lg font-medium tracking-tight">{title}</h2>
      <p className="max-w-sm text-[13px] leading-relaxed text-muted-foreground">
        {text}
      </p>
      {action && <div className="pt-1">{action}</div>}
    </div>
  )
}

const dateTime = new Intl.DateTimeFormat("de-DE", {
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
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
      <p className="px-5 py-6 text-[13px] text-muted-foreground">
        Noch keine Aufträge.
      </p>
    )
  }
  return (
    <div className="flex-1 overflow-y-auto px-2 pb-4">
      <ul>
        {sessions.map((s) => (
          <li key={s.id}>
            <button
              type="button"
              className="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none"
              onClick={() => onOpen(s.id)}
            >
              <span
                aria-hidden
                className={cn(
                  "size-1.5 shrink-0 rounded-full",
                  sessionStatus[s.status].dot
                )}
              />
              <span className="min-w-0 flex-1 truncate text-[13px]">
                {s.title}
              </span>
              <span className="shrink-0 text-[12px] text-muted-foreground tabular-nums">
                <span className="sr-only">
                  {sessionStatus[s.status].label},{" "}
                </span>
                {dateTime.format(new Date(s.updatedAt))}
              </span>
            </button>
          </li>
        ))}
      </ul>
      <Link
        href="/assistant"
        className="mt-2 block px-3 py-2 text-[12px] text-muted-foreground hover:text-foreground"
      >
        Alle Aufträge
      </Link>
    </div>
  )
}
