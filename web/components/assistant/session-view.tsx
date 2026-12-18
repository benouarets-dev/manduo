"use client"

import {
  ArrowUpIcon,
  MapPinIcon,
  RotateCcwIcon,
  SquareIcon,
  XIcon,
} from "lucide-react"
import { usePathname, useRouter } from "next/navigation"
import { useEffect, useMemo, useRef, useState, useTransition } from "react"
import { toast } from "sonner"

import { Spinner } from "@/components/ui/spinner"
import { cn } from "cn"
import { scrollBehavior } from "@/lib/utils"

import {
  answerAssistant,
  cancelAssistant,
  decideAssistant,
  sendAssistantMessage,
  startAssistant,
  type AssistantEvent,
  type Detail,
  type Session,
} from "./actions"
import { pageContext } from "./context"
import {
  blocks,
  flashMain,
  LatestRecords,
  latestRecords,
  merge,
  resultPath,
  text,
  working,
} from "./session-helpers"
import { Bubble, Intro, Rail } from "./session-rail"

/** Live-Ansicht eines Auftrags: Arbeitsspur, Fragen, Freigaben und Eingabe. */
export function SessionView({
  initial,
  onStarted,
  onSession,
  footnote,
  inputId,
  className,
}: {
  initial: Detail | null
  /** Meldet die ID eines neu gestarteten Auftrags. */
  onStarted?: (id: string) => void
  /** Meldet jeden neuen Stand des Auftrags, etwa für Titel und Status im Panel. */
  onSession?: (session: Session) => void
  /** Leise Zeile unter der Eingabe, etwa der Monatsverbrauch. */
  footnote?: React.ReactNode
  /** ID des Eingabefelds, damit andere Teile (Tastenkürzel) es fokussieren können. */
  inputId?: string
  className?: string
}) {
  const pathname = usePathname()
  const router = useRouter()
  const context = pageContext(pathname)
  const [session, setSession] = useState<Session | null>(
    initial?.session ?? null
  )
  const [events, setEvents] = useState<AssistantEvent[]>(initial?.events ?? [])
  const [draft, setDraft] = useState("")
  const [withContext, setWithContext] = useState(true)
  const [contextFor, setContextFor] = useState(pathname)
  const [pending, startTransition] = useTransition()
  const scroller = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLTextAreaElement>(null)
  const sessionID = session?.id
  const revRef = useRef(0)

  // Auf einer neuen Seite gilt deren Bezug wieder.
  if (contextFor !== pathname) {
    setContextFor(pathname)
    setWithContext(true)
  }

  useEffect(() => {
    revRef.current = Math.max(0, ...events.map((e) => e.rev))
  }, [events])

  useEffect(() => {
    if (session) onSession?.(session)
  }, [session, onSession])

  // Live mitansehen: Ändert der Assistent, was gerade offen ist, lädt die Seite ihre Daten neu
  // und zeigt kurz, dass sich etwas getan hat. Bereits bekannte Ergebnisse lösen nichts aus.
  const seen = useRef<Set<string> | null>(null)
  useEffect(() => {
    if (seen.current === null) {
      seen.current = new Set(events.filter(resultPath).map((e) => e.id))
      return
    }
    const fresh = events.filter(
      (e) => resultPath(e) && !seen.current?.has(e.id)
    )
    if (fresh.length === 0) return
    for (const e of fresh) seen.current.add(e.id)
    const here = fresh.find((e) => resultPath(e) === pathname)
    const below = fresh.some((e) => resultPath(e).startsWith(pathname + "/"))
    if (!here && !below) return
    router.refresh()
    if (here) flashMain()
  }, [events, pathname, router])

  // Live-Strom: neue und geänderte Einträge kommen, sobald der Worker sie schreibt.
  useEffect(() => {
    if (!sessionID) return
    const source = new EventSource(
      `/api/assistant/sessions/${encodeURIComponent(sessionID)}/events?since=${revRef.current}`
    )
    source.onmessage = (message) => {
      try {
        const detail = JSON.parse(message.data) as Detail
        setSession(detail.session)
        setEvents((list) => merge(list, detail.events))
      } catch {
        // Unvollständige Nachricht; der nächste Abgleich bringt den Stand.
      }
    }
    return () => source.close()
  }, [sessionID])

  // Neue Einträge sichtbar halten, solange man unten mitliest.
  useEffect(() => {
    const el = scroller.current
    if (!el) return
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 240) {
      el.scrollTo({ top: el.scrollHeight, behavior: scrollBehavior() })
    }
  }, [events, session?.status])

  const canWrite =
    !session || ["idle", "failed", "cancelled"].includes(session.status)
  const page = withContext && context.label ? pathname : ""

  function send(message: string) {
    if (!message.trim() || pending) return
    startTransition(async () => {
      const result = session
        ? await sendAssistantMessage(session.id, message.trim(), page)
        : await startAssistant(message.trim(), page)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setDraft("")
      setSession(result.data)
      if (!session) onStarted?.(result.data.id)
    })
  }

  function update(
    promise: Promise<Awaited<ReturnType<typeof cancelAssistant>>>
  ) {
    startTransition(async () => {
      const result = await promise
      if (!result.ok) toast.error(result.error)
      else setSession(result.data)
    })
  }

  const grouped = useMemo(() => blocks(events), [events])
  const latest = useMemo(() => latestRecords(events), [events])
  const stepRunning = events.some(
    (e) => e.kind === "tool" && e.status === "running"
  )
  const finalMessage =
    session?.status === "idle"
      ? [...events].reverse().find((e) => e.kind === "message")?.id
      : undefined

  return (
    <div className={cn("flex min-h-0 flex-col", className)}>
      <div
        ref={scroller}
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 py-6"
        aria-live="polite"
      >
        {!session && events.length === 0 ? (
          <Intro
            suggestions={context.suggestions}
            onPick={(prompt) => {
              setDraft(prompt)
              input.current?.focus()
            }}
          />
        ) : (
          <LatestRecords value={latest}>
            <div className="space-y-5">
              {grouped.map((block, index) =>
                block.kind === "user" ? (
                  <Bubble key={block.event.id} at={block.event.createdAt}>
                    {text(block.event.data, "text")}
                  </Bubble>
                ) : (
                  <Rail
                    key={block.events[0].id}
                    events={block.events}
                    session={session}
                    busy={pending}
                    finalMessage={finalMessage}
                    thinking={
                      index === grouped.length - 1 &&
                      working(session?.status) &&
                      !stepRunning
                    }
                    onAnswer={(answer) =>
                      session && update(answerAssistant(session.id, answer))
                    }
                    onDecide={(approve, note, changes) =>
                      session &&
                      update(
                        decideAssistant(session.id, approve, note, changes)
                      )
                    }
                  />
                )
              )}
              {grouped.at(-1)?.kind === "user" && working(session?.status) && (
                <Rail
                  events={[]}
                  session={session}
                  busy={pending}
                  thinking
                  onAnswer={() => {}}
                  onDecide={() => {}}
                />
              )}
              {session?.status === "failed" && (
                <div className="flex flex-wrap items-center gap-3 pl-5 text-[13px]">
                  {session.error && (
                    <span role="alert" className="text-destructive">
                      {session.error}
                    </span>
                  )}
                  <button
                    type="button"
                    disabled={pending}
                    onClick={() => send("Bitte versuche es erneut.")}
                    className="inline-flex items-center gap-1.5 font-medium text-foreground hover:underline focus-visible:underline focus-visible:outline-none disabled:opacity-50"
                  >
                    <RotateCcwIcon aria-hidden className="size-3.5" />
                    Erneut versuchen
                  </button>
                </div>
              )}
            </div>
          </LatestRecords>
        )}
      </div>

      <div className="px-3 pt-1 pb-3">
        <div className="rounded-2xl border bg-background shadow-xs transition-shadow focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50">
          {session && !canWrite ? (
            <div className="flex items-center gap-3 py-2 pr-2 pl-4 text-[13px] text-muted-foreground">
              <span className="flex flex-1 items-center gap-2">
                {working(session.status) && (
                  <span
                    aria-hidden
                    className="size-1.5 rounded-full bg-primary motion-safe:animate-pulse"
                  />
                )}
                {session.status === "waiting_input"
                  ? "Wartet auf deine Antwort"
                  : session.status === "waiting_approval"
                    ? "Wartet auf deine Freigabe"
                    : "Arbeitet – du kannst zuschauen"}
              </span>
              <button
                type="button"
                aria-label="Auftrag abbrechen"
                title="Abbrechen"
                disabled={pending}
                onClick={() => update(cancelAssistant(session.id))}
                className="flex size-8 items-center justify-center rounded-full border text-foreground transition-colors hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none disabled:opacity-50"
              >
                <SquareIcon aria-hidden className="size-3 fill-current" />
              </button>
            </div>
          ) : (
            <form
              className="p-2 pl-4"
              onSubmit={(e) => {
                e.preventDefault()
                send(draft)
              }}
            >
              {context.label && (
                <div className="pt-1 pb-1.5">
                  {withContext ? (
                    <span className="inline-flex h-6 items-center gap-1 rounded-full bg-muted pr-1 pl-2 text-[12px] text-muted-foreground">
                      <MapPinIcon aria-hidden className="size-3" />
                      {context.label}
                      <button
                        type="button"
                        aria-label={`Bezug „${context.label}“ entfernen`}
                        onClick={() => setWithContext(false)}
                        className="flex size-4 items-center justify-center rounded-full hover:bg-background hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
                      >
                        <XIcon aria-hidden className="size-3" />
                      </button>
                    </span>
                  ) : (
                    <button
                      type="button"
                      onClick={() => setWithContext(true)}
                      className="inline-flex h-6 items-center gap-1 rounded-full border border-dashed px-2 text-[12px] text-muted-foreground hover:text-foreground"
                    >
                      <MapPinIcon aria-hidden className="size-3" />
                      {context.label} einbeziehen
                    </button>
                  )}
                </div>
              )}
              <div className="flex items-end gap-2">
                <textarea
                  ref={input}
                  id={inputId}
                  value={draft}
                  rows={1}
                  maxLength={8000}
                  aria-label="Auftrag an den KI-Assistenten"
                  aria-describedby={inputId ? `${inputId}-hint` : undefined}
                  placeholder={
                    session
                      ? "Antworten oder weitermachen …"
                      : "Aufgabe beschreiben …"
                  }
                  className="[field-sizing:content] max-h-40 min-h-8 flex-1 resize-none bg-transparent py-1.5 text-sm outline-none placeholder:text-muted-foreground"
                  onChange={(e) => setDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (
                      e.key === "Enter" &&
                      !e.shiftKey &&
                      !e.nativeEvent.isComposing
                    ) {
                      e.preventDefault()
                      send(draft)
                    }
                  }}
                />
                <button
                  type="submit"
                  aria-label="Senden"
                  disabled={pending || !draft.trim()}
                  className="flex size-8 shrink-0 items-center justify-center rounded-full bg-foreground text-background transition-opacity focus-visible:ring-3 focus-visible:ring-ring/40 focus-visible:outline-none disabled:opacity-20"
                >
                  {pending ? (
                    <Spinner className="size-3.5" />
                  ) : (
                    <ArrowUpIcon aria-hidden className="size-4" />
                  )}
                </button>
              </div>
              {inputId && (
                <p id={`${inputId}-hint`} className="sr-only">
                  Enter sendet, Umschalt und Enter für eine neue Zeile.
                </p>
              )}
            </form>
          )}
        </div>
        {footnote && (
          <div className="px-2 pt-2 text-xs text-muted-foreground">
            {footnote}
          </div>
        )}
      </div>
    </div>
  )
}
