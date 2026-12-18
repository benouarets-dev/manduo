"use client"

import {
  CheckIcon,
  ChevronDownIcon,
  HistoryIcon,
  Maximize2Icon,
  Minimize2Icon,
  PanelRightIcon,
  PlusIcon,
  SparklesIcon,
} from "lucide-react"
import dynamic from "next/dynamic"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { useEffect, useId, useState, useTransition } from "react"
import { toast } from "sonner"

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Spinner } from "@/components/ui/spinner"
import { cn } from "cn"

import {
  getAssistantSession,
  getAssistantStatus,
  listAssistantSessions,
  setAssistantMode,
  type AssistantStatus,
  type Detail,
  type Session,
} from "./actions"
import { useTyping } from "@/hooks/use-typing"

import { assistantModes, type AssistantMode } from "./mode"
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
    // Ohne Speicher startet der Assistent einfach mit einem neuen Auftrag.
  }
}

/**
 * Der Assistent in der Verwaltung: unten rechts zum Aufklappen oder als feste Seitenleiste.
 * Die Seitenleiste fällt auf schmalen Bildschirmen auf das Fenster unten rechts zurück. Er bleibt
 * beim Zuklappen geladen, damit der Live-Strom weiterläuft und der Knopf den Stand zeigt.
 */

// Die Sitzungsansicht (Markdown, Karten, Freigaben) lädt nach der Seite, damit
// sie nicht in jedem Seitenaufruf der Verwaltung mitgeladen werden muss.
const SessionView = dynamic(
  () => import("./session-view").then((m) => m.SessionView),
  {
    ssr: false,
    loading: () => (
      <div className="flex flex-1 items-center justify-center">
        <Spinner />
      </div>
    ),
  }
)

export function AssistantDock({
  mode,
}: {
  mode: Exclude<AssistantMode, "off">
}) {
  const panelId = useId()
  const inputId = useId()
  const [expanded, setExpanded] = useState(false)
  const [large, setLarge] = useState(false)
  const [status, setStatus] = useState<AssistantStatus | null>(null)
  const [detail, setDetail] = useState<Detail | null>(null)
  const [sessions, setSessions] = useState<Session[] | null>(null)
  const [view, setView] = useState<"session" | "list">("session")
  const [current, setCurrent] = useState<Session | null>(null)
  const [loading, startTransition] = useTransition()
  const sidebar = mode === "sidebar"

  function load(id: string | null) {
    startTransition(async () => {
      const [st, found] = await Promise.all([
        getAssistantStatus(),
        id ? getAssistantSession(id) : Promise.resolve(null),
      ])
      if (st.ok) setStatus(st.data)
      if (found?.ok) setDetail(found.data)
      else {
        setDetail(null)
        if (id) remember(null)
      }
    })
  }

  useEffect(() => {
    load(remembered())
  }, [])

  // ⌘J / Strg+J öffnet den Assistenten und setzt den Cursor in die Eingabe; erneut drücken klappt zu.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key.toLowerCase() !== "j" || !(e.metaKey || e.ctrlKey) || e.altKey)
        return
      e.preventDefault()
      const docked = sidebar && window.matchMedia("(min-width: 1024px)").matches
      const input = document.getElementById(inputId)
      if (docked || !expanded || document.activeElement !== input) {
        setExpanded(true)
        setView("session")
        requestAnimationFrame(() => document.getElementById(inputId)?.focus())
      } else {
        setExpanded(false)
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [expanded, sidebar, inputId])

  function open() {
    setExpanded(true)
    requestAnimationFrame(() => document.getElementById(inputId)?.focus())
  }

  function showList() {
    setView("list")
    startTransition(async () => {
      const result = await listAssistantSessions()
      if (result.ok) setSessions(result.data)
    })
  }

  const ready = status?.available && status.active
  const attention =
    current &&
    ["queued", "running", "waiting_input", "waiting_approval"].includes(
      current.status
    )
      ? sessionStatus[current.status].dot
      : null
  const typing = useTyping()
  const waiting =
    current?.status === "waiting_input" ||
    current?.status === "waiting_approval"

  return (
    <>
      <button
        type="button"
        aria-label={
          waiting
            ? "KI-Assistent öffnen – wartet auf dich"
            : "KI-Assistent öffnen"
        }
        title="KI-Assistent (⌘J)"
        aria-expanded={expanded}
        aria-controls={panelId}
        data-slot="assistant-launcher"
        onClick={open}
        className={cn(
          "no-print fixed right-4 bottom-4 z-40 flex size-12 items-center justify-center rounded-full bg-foreground text-background shadow-lg transition-transform hover:scale-105 focus-visible:ring-4 focus-visible:ring-ring/40 focus-visible:outline-none motion-reduce:transition-none",
          expanded && "hidden",
          sidebar && "lg:hidden",
          typing && "max-lg:hidden"
        )}
      >
        <SparklesIcon aria-hidden className="size-5" />
        {waiting && (
          <span
            aria-hidden
            className="absolute inset-0 rounded-full ring-2 ring-ring/60 motion-safe:animate-ping"
          />
        )}
        {attention && (
          <span
            aria-hidden
            className={cn(
              "absolute top-0.5 right-0.5 size-3 rounded-full ring-2 ring-background",
              attention
            )}
          />
        )}
      </button>

      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- Escape schließt das Panel; Tastenweiche für den Inhalt */}
      <aside
        id={panelId}
        aria-label="KI-Assistent"
        data-slot={sidebar ? "assistant-sidebar" : undefined}
        onKeyDown={(e) => {
          if (e.key === "Escape" && expanded) {
            e.stopPropagation()
            setExpanded(false)
          }
        }}
        className={cn(
          "no-print z-40 flex-col overflow-hidden bg-background",
          // Fenster unten rechts (auch die Seitenleiste auf schmalen Bildschirmen)
          "fixed right-2 bottom-2 left-2 h-[min(42rem,calc(100dvh-1rem))] rounded-2xl border shadow-2xl transition-[width,height] duration-200 motion-reduce:transition-none sm:right-4 sm:bottom-4 sm:left-auto",
          large
            ? "sm:h-[calc(100dvh-2rem)] sm:w-[min(48rem,calc(100vw-2rem))]"
            : "sm:h-[min(42rem,calc(100dvh-6rem))] sm:w-[26rem]",
          expanded
            ? "flex origin-bottom-right motion-safe:animate-in motion-safe:zoom-in-95 motion-safe:fade-in"
            : "hidden",
          sidebar &&
            "lg:top-12 lg:right-0 lg:bottom-0 lg:left-auto lg:z-20 lg:flex lg:h-auto lg:w-96 lg:animate-none lg:rounded-none lg:border-y-0 lg:border-r-0 lg:border-l lg:shadow-none"
        )}
      >
        <header className="flex h-14 shrink-0 items-center gap-2 border-b border-transparent pr-2 pl-5">
          <div className="min-w-0 flex-1">
            <h2 className="truncate text-sm font-medium">
              {view === "list"
                ? "Verlauf"
                : (current?.title ?? "Neuer Auftrag")}
            </h2>
            {current && view === "session" && (
              <p className="flex items-center gap-1.5 text-[12px] text-muted-foreground">
                <span
                  aria-hidden
                  className={cn(
                    "size-1.5 shrink-0 rounded-full",
                    sessionStatus[current.status].dot
                  )}
                />
                {sessionStatus[current.status].label}
              </p>
            )}
          </div>
          <div className="flex items-center gap-0.5">
            {ready && (
              <>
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
              </>
            )}
            <ModeMenu mode={mode} />
            <IconButton
              label={large ? "Verkleinern" : "Vergrößern"}
              className={cn("hidden sm:flex", sidebar && "lg:hidden")}
              onClick={() => setLarge((v) => !v)}
            >
              {large ? (
                <Minimize2Icon aria-hidden className="size-4" />
              ) : (
                <Maximize2Icon aria-hidden className="size-4" />
              )}
            </IconButton>
            <IconButton
              label="Zuklappen"
              className={sidebar ? "lg:hidden" : undefined}
              onClick={() => setExpanded(false)}
            >
              <ChevronDownIcon aria-hidden className="size-4" />
            </IconButton>
          </div>
        </header>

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
            className="min-h-0 flex-1"
            onStarted={(id) => remember(id)}
            onSession={setCurrent}
            inputId={inputId}
            footnote={
              <span className="flex items-center justify-between gap-2">
                <span>
                  Entwürfe ja · Festsetzen und Versenden bleiben bei dir
                </span>
                <span className="shrink-0 tabular-nums">
                  {Math.min(
                    100,
                    Math.round(
                      (status.tokensUsed / Math.max(1, status.tokenLimit)) * 100
                    )
                  )}{" "}
                  % genutzt
                </span>
              </span>
            }
          />
        )}
      </aside>
    </>
  )
}

/** Auswahl der Anzeige; gilt für die Person in diesem Browser. */
export function ModeMenu({ mode }: { mode: AssistantMode }) {
  const router = useRouter()
  const [, startTransition] = useTransition()
  function choose(next: AssistantMode) {
    if (next === mode) return
    startTransition(async () => {
      await setAssistantMode(next)
      if (next === "off") {
        toast("Assistent ausgeblendet.", {
          description: "Einschalten kannst du ihn unter System → KI-Assistent.",
        })
      }
      router.refresh()
    })
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <button
            type="button"
            aria-label="Anzeige des Assistenten"
            title="Anzeige"
            className="flex size-8 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none data-popup-open:bg-muted"
          />
        }
      >
        <PanelRightIcon aria-hidden className="size-4" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Anzeige</DropdownMenuLabel>
          {assistantModes.map((m) => (
            <DropdownMenuItem key={m.value} onClick={() => choose(m.value)}>
              <span className="flex flex-1 flex-col">
                <span>{m.label}</span>
                <span className="text-xs text-muted-foreground">
                  {m.description}
                </span>
              </span>
              {m.value === mode && (
                <CheckIcon aria-hidden className="size-4 shrink-0" />
              )}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function IconButton({
  label,
  pressed,
  onClick,
  className,
  children,
}: {
  label: string
  pressed?: boolean
  onClick: () => void
  className?: string
  children: React.ReactNode
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-pressed={pressed}
      onClick={onClick}
      className={cn(
        "flex size-8 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none aria-pressed:bg-muted aria-pressed:text-foreground",
        className
      )}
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
      <h3 className="text-lg font-medium tracking-tight">{title}</h3>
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
