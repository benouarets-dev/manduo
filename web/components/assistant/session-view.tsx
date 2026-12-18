"use client"

import {
  ArrowRightIcon,
  ArrowUpIcon,
  CheckIcon,
  ChevronRightIcon,
  CopyIcon,
  MapPinIcon,
  PencilIcon,
  RotateCcwIcon,
  SquareIcon,
  XIcon,
} from "lucide-react"
import Link from "next/link"
import { usePathname, useRouter } from "next/navigation"
import {
  createContext,
  use,
  useEffect,
  useMemo,
  useRef,
  useState,
  useTransition,
} from "react"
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
import { AssistantMarkdown } from "./markdown"
import { asChanges, asRecord, ChangeList, RecordCard } from "./record-card"

const working = (s?: Session["status"]) => s === "queued" || s === "running"

/** Je Entwurf zeigt nur der jüngste Schritt die Karte; ältere Stände wären veraltet. */
const LatestRecords = createContext<Set<string>>(new Set())

function latestRecords(events: AssistantEvent[]) {
  const last = new Map<string, string>()
  for (const e of events) {
    const record = asRecord(e.data.record)
    if (record) last.set(record.id, e.id)
  }
  return new Set(last.values())
}

/** Ergebnis eines Schritts, das die offene Seite betrifft (für die Live-Aktualisierung). */
function resultPath(e: AssistantEvent) {
  if (e.status !== "done") return ""
  const href = text(e.data, "href")
  return href.split(/[?#]/)[0]
}

/** Lässt den Inhaltsbereich kurz aufleuchten, wenn der Assistent ihn geändert hat. */
function flashMain() {
  const main = document.getElementById("main-content")
  if (!main) return
  main.removeAttribute("data-assistant-flash")
  // Neustart der Animation erzwingen.
  void main.offsetWidth
  main.setAttribute("data-assistant-flash", "")
  window.setTimeout(() => main.removeAttribute("data-assistant-flash"), 1800)
}

function merge(list: AssistantEvent[], incoming: AssistantEvent[]) {
  if (incoming.length === 0) return list
  const byID = new Map(list.map((e) => [e.id, e]))
  for (const e of incoming) byID.set(e.id, e)
  return [...byID.values()].sort((a, b) =>
    a.createdAt === b.createdAt
      ? a.id.localeCompare(b.id)
      : a.createdAt.localeCompare(b.createdAt)
  )
}

function text(data: AssistantEvent["data"], key: string) {
  const v = data[key]
  return typeof v === "string" ? v : ""
}

const time = new Intl.DateTimeFormat("de-DE", {
  hour: "2-digit",
  minute: "2-digit",
})

/** Nachrichten der Person stehen frei; alles, was der Assistent tut, läuft an einer Linie entlang. */
type Block =
  | { kind: "user"; event: AssistantEvent }
  | { kind: "rail"; events: AssistantEvent[] }

function blocks(events: AssistantEvent[]): Block[] {
  const out: Block[] = []
  for (const event of events) {
    const last = out.at(-1)
    if (event.kind === "user") out.push({ kind: "user", event })
    else if (last?.kind === "rail") last.events.push(event)
    else out.push({ kind: "rail", events: [event] })
  }
  return out
}

const isStep = (e: AssistantEvent) =>
  e.kind === "tool" || (e.kind === "approval" && e.status !== "pending")

/** Ab so vielen erledigten Schritten am Stück fasst die Spur sie zusammen. */
const collapseAfter = 3

type Item =
  | { kind: "event"; event: AssistantEvent }
  | { kind: "steps"; events: AssistantEvent[] }

function items(events: AssistantEvent[]): Item[] {
  const out: Item[] = []
  let run: AssistantEvent[] = []
  const flush = () => {
    if (
      run.length > collapseAfter &&
      run.every((e) => e.status !== "running")
    ) {
      out.push({ kind: "steps", events: run })
    } else {
      for (const event of run) out.push({ kind: "event", event })
    }
    run = []
  }
  for (const event of events) {
    // Schritte mit Ergebnis (etwa ein Entwurf) bleiben immer sichtbar.
    if (isStep(event) && !text(event.data, "href")) run.push(event)
    else {
      flush()
      out.push({ kind: "event", event })
    }
  }
  flush()
  return out
}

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
          <div className="px-2 pt-2 text-[11px] text-muted-foreground">
            {footnote}
          </div>
        )}
      </div>
    </div>
  )
}

function Intro({
  suggestions,
  onPick,
}: {
  suggestions: string[]
  onPick: (prompt: string) => void
}) {
  return (
    <div className="flex min-h-full flex-col justify-end gap-6 pb-2">
      <div className="space-y-1.5">
        <h2 className="text-lg font-medium tracking-tight">
          Was soll ich erledigen?
        </h2>
        <p className="max-w-sm text-[13px] leading-relaxed text-muted-foreground">
          Ich suche Daten zusammen und bereite Entwürfe vor. Festsetzen,
          Versenden und Löschen bleiben bei dir.
        </p>
      </div>
      <ul className="divide-y border-y">
        {suggestions.map((s) => (
          <li key={s}>
            <button
              type="button"
              onClick={() => onPick(s)}
              className="group flex w-full items-center gap-3 py-2.5 text-left text-[13px] text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground focus-visible:outline-none"
            >
              <span className="flex-1">{s}</span>
              <ArrowRightIcon
                aria-hidden
                className="size-3.5 -translate-x-1 opacity-0 transition group-hover:translate-x-0 group-hover:opacity-100 group-focus-visible:opacity-100 motion-reduce:transition-none"
              />
            </button>
          </li>
        ))}
      </ul>
    </div>
  )
}

function Bubble({ children, at }: { children: React.ReactNode; at: string }) {
  return (
    <div
      title={time.format(new Date(at))}
      className="ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-md bg-muted px-3.5 py-2 text-sm whitespace-pre-wrap motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1"
    >
      {children}
    </div>
  )
}

/**
 * Die Arbeitsspur: eine feine Linie neben allem, was der Assistent tut. Schritte tragen einen
 * Punkt, der aktuelle pulsiert; Text und Karten laufen an derselben Linie entlang.
 */
function Rail({
  events,
  session,
  busy,
  thinking,
  finalMessage,
  onAnswer,
  onDecide,
}: {
  events: AssistantEvent[]
  session: Session | null
  busy: boolean
  thinking: boolean
  finalMessage?: string
  onAnswer: (answer: string) => void
  onDecide: (
    approve: boolean,
    note: string,
    changes: Record<string, string>
  ) => void
}) {
  const list = useMemo(() => items(events), [events])
  return (
    <ol className="relative space-y-3 pl-5 before:absolute before:top-2 before:bottom-2 before:left-[3px] before:w-px before:bg-border">
      {list.map((item) =>
        item.kind === "steps" ? (
          <Steps key={item.events[0].id} events={item.events} />
        ) : (
          <RailItem
            key={item.event.id}
            event={item.event}
            session={session}
            busy={busy}
            final={item.event.id === finalMessage}
            onAnswer={onAnswer}
            onDecide={onDecide}
          />
        )
      )}
      {thinking && (
        <li className="relative text-[13px] leading-5 text-muted-foreground">
          <Dot className="bg-primary motion-safe:animate-pulse" />
          <span className="motion-safe:animate-pulse">Denkt nach …</span>
        </li>
      )}
    </ol>
  )
}

function Dot({ className }: { className: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        "absolute top-[7px] -left-5 size-[7px] rounded-full ring-3 ring-background",
        className
      )}
    />
  )
}

/** Mehrere erledigte Schritte am Stück, eingeklappt. */
function Steps({ events }: { events: AssistantEvent[] }) {
  const [open, setOpen] = useState(false)
  if (open) {
    return (
      <>
        {events.map((event) => (
          <Step key={event.id} event={event} />
        ))}
      </>
    )
  }
  return (
    <li className="relative text-[13px] leading-5">
      <Dot className="bg-muted-foreground/50" />
      <button
        type="button"
        aria-expanded={false}
        onClick={() => setOpen(true)}
        className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground focus-visible:text-foreground focus-visible:outline-none"
      >
        {events.length} Schritte erledigt
        <ChevronRightIcon aria-hidden className="size-3.5" />
      </button>
    </li>
  )
}

const approvalNote: Record<string, string> = {
  approved: "freigegeben",
  done: "freigegeben",
  failed: "fehlgeschlagen",
  rejected: "abgelehnt",
  cancelled: "abgebrochen",
}

function Step({ event }: { event: AssistantEvent }) {
  const data = event.data
  const latest = use(LatestRecords)
  const record = asRecord(data.record)
  const href = text(data, "href")
  const summary = text(data, "summary")
  const label = text(data, "label")
  const result = text(data, "result")
  const failed = event.status === "failed" || event.status === "rejected"
  const query = summary.startsWith(label + ": ")
    ? summary.slice(label.length + 2)
    : ""
  const card = !!record && latest.has(event.id)
  const detail =
    event.kind === "approval"
      ? [
          approvalNote[event.status],
          Array.isArray(data.edited) ? "von dir angepasst" : "",
          result,
        ]
          .filter(Boolean)
          .join(" · ")
      : event.status === "running"
        ? query
        : card
          ? ""
          : result || query
  return (
    <li
      className="relative text-[13px] leading-5 motion-safe:animate-in motion-safe:fade-in"
      title={time.format(new Date(event.createdAt))}
    >
      <Dot
        className={
          event.status === "running"
            ? "bg-primary motion-safe:animate-pulse"
            : failed
              ? "bg-destructive"
              : event.status === "cancelled"
                ? "bg-muted-foreground/30"
                : href
                  ? "bg-foreground"
                  : "bg-muted-foreground/50"
        }
      />
      <span
        className={
          event.status === "running" || href
            ? "text-foreground"
            : "text-muted-foreground"
        }
      >
        {label}
      </span>
      {detail && <span className="text-muted-foreground"> · {detail}</span>}
      {href && !card && (
        <Link
          href={href}
          className="ml-2 inline-flex items-center gap-0.5 font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline focus-visible:outline-none"
        >
          Öffnen
          <ArrowRightIcon aria-hidden className="size-3" />
        </Link>
      )}
      {text(data, "error") && (
        <p className="text-destructive">{text(data, "error")}</p>
      )}
      {"changes" in data && <ChangeList changes={asChanges(data.changes)} />}
      {card && <RecordCard record={record} />}
    </li>
  )
}

function RailItem({
  event,
  session,
  busy,
  final,
  onAnswer,
  onDecide,
}: {
  event: AssistantEvent
  session: Session | null
  busy: boolean
  final: boolean
  onAnswer: (answer: string) => void
  onDecide: (
    approve: boolean,
    note: string,
    changes: Record<string, string>
  ) => void
}) {
  const data = event.data
  const open = event.status === "pending"
  switch (event.kind) {
    case "tool":
      return <Step event={event} />
    case "message":
      return (
        <li className="group/message motion-safe:animate-in motion-safe:fade-in">
          <AssistantMarkdown text={text(data, "text")} />
          {final && <CopyButton value={text(data, "text")} />}
        </li>
      )
    case "question":
      if (open && session?.status === "waiting_input") {
        return (
          <li className="relative">
            <Dot className="bg-muted-foreground" />
            <QuestionCard event={event} busy={busy} onAnswer={onAnswer} />
          </li>
        )
      }
      return (
        <li className="space-y-1 text-sm leading-relaxed">
          <p>{text(data, "question")}</p>
          {text(data, "answer") && (
            <p className="text-[13px] text-muted-foreground">
              Deine Antwort:{" "}
              <span className="text-foreground">{text(data, "answer")}</span>
            </p>
          )}
        </li>
      )
    case "approval":
      if (!open) return <Step event={event} />
      return (
        <li className="relative">
          <Dot className="bg-muted-foreground" />
          <ApprovalCard
            event={event}
            open={session?.status === "waiting_approval"}
            busy={busy}
            onDecide={onDecide}
          />
        </li>
      )
    default:
      return (
        <li
          className={cn(
            "text-[13px]",
            event.status === "failed"
              ? "text-destructive"
              : "text-muted-foreground"
          )}
        >
          {text(data, "text")}
        </li>
      )
  }
}

function CopyButton({ value }: { value: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <>
      <button
        type="button"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value)
            setCopied(true)
            setTimeout(() => setCopied(false), 1500)
          } catch {
            toast.error("Kopieren hat nicht funktioniert.")
          }
        }}
        className="mt-2 inline-flex h-7 items-center gap-1.5 rounded-full px-2 text-[12px] text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none"
      >
        {copied ? (
          <CheckIcon aria-hidden className="size-3.5" />
        ) : (
          <CopyIcon aria-hidden className="size-3.5" />
        )}
        {copied ? "Kopiert" : "Kopieren"}
      </button>
      <span role="status" className="sr-only">
        {copied ? "In die Zwischenablage kopiert" : ""}
      </span>
    </>
  )
}

function Card({
  eyebrow,
  children,
}: {
  eyebrow: string
  children: React.ReactNode
}) {
  return (
    <section className="space-y-3 rounded-2xl border bg-card p-4 shadow-xs motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1">
      <p className="text-[12px] font-medium text-foreground dark:text-muted-foreground">
        {eyebrow}
      </p>
      {children}
    </section>
  )
}

const pill =
  "inline-flex h-8 items-center gap-1.5 rounded-full px-3.5 text-[13px] font-medium transition-colors focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none disabled:opacity-50"

function QuestionCard({
  event,
  busy,
  onAnswer,
}: {
  event: AssistantEvent
  busy: boolean
  onAnswer: (answer: string) => void
}) {
  const [answer, setAnswer] = useState("")
  const options = Array.isArray(event.data.options)
    ? (event.data.options as unknown[]).filter(
        (o): o is string => typeof o === "string"
      )
    : []
  return (
    <Card eyebrow="Frage an dich">
      <p className="text-sm leading-relaxed">{text(event.data, "question")}</p>
      {options.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {options.map((option) => (
            <button
              key={option}
              type="button"
              disabled={busy}
              onClick={() => onAnswer(option)}
              className={cn(pill, "border hover:bg-muted")}
            >
              {option}
            </button>
          ))}
        </div>
      )}
      <form
        className="flex items-center gap-2 rounded-full border py-1 pr-1 pl-3.5 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50"
        onSubmit={(e) => {
          e.preventDefault()
          if (answer.trim()) onAnswer(answer.trim())
        }}
      >
        <input
          value={answer}
          maxLength={4000}
          aria-label="Eigene Antwort"
          placeholder="Eigene Antwort"
          className="h-7 flex-1 bg-transparent text-[13px] outline-none placeholder:text-muted-foreground"
          onChange={(e) => setAnswer(e.target.value)}
        />
        <button
          type="submit"
          aria-label="Antwort senden"
          disabled={busy || !answer.trim()}
          className="flex size-7 items-center justify-center rounded-full bg-foreground text-background disabled:opacity-20"
        >
          <ArrowUpIcon aria-hidden className="size-3.5" />
        </button>
      </form>
    </Card>
  )
}

/** Lesbare Felder der geplanten Aktion; IDs stehen nur in den Rohdaten. */
const fieldLabels: Record<string, string> = {
  title: "Titel",
  kind: "Art",
  subject: "Betreff",
  body: "Text",
  description: "Beschreibung",
  name: "Name",
  firstName: "Vorname",
  lastName: "Nachname",
  email: "E-Mail",
  phone: "Telefon",
  street: "Straße",
  postalCode: "PLZ",
  city: "Ort",
  country: "Land",
  dueDate: "Fällig am",
  priority: "Priorität",
}

/** Auswahlfelder; die Werte entsprechen den enum-Werten der Werkzeuge. */
const choices: Record<string, Record<string, string>> = {
  kind: { note: "Notiz", call: "Anruf", email: "E-Mail", meeting: "Termin" },
  priority: { low: "Niedrig", medium: "Mittel", high: "Hoch" },
}

const customerKinds: Record<string, string> = {
  organization: "Firma",
  person: "Person",
}

const longFields = new Set(["body", "description"])

const dateFormat = new Intl.DateTimeFormat("de-DE", { dateStyle: "medium" })

function display(key: string, value: string) {
  if (choices[key]?.[value]) return choices[key][value]
  if (key === "kind" && customerKinds[value]) return customerKinds[value]
  if (key === "dueDate" && /^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return dateFormat.format(new Date(value + "T00:00:00"))
  }
  return value
}

function argumentValues(args: unknown): Record<string, string> {
  if (!args || typeof args !== "object") return {}
  return Object.fromEntries(
    Object.entries(args as Record<string, unknown>).flatMap(([k, v]) =>
      typeof v === "string" || typeof v === "number" ? [[k, String(v)]] : []
    )
  )
}

const fieldClass =
  "w-full rounded-lg border bg-background px-2.5 py-1.5 text-[13px] outline-none focus:border-ring focus:ring-3 focus:ring-ring/50"

function ApprovalCard({
  event,
  open,
  busy,
  onDecide,
}: {
  event: AssistantEvent
  open: boolean
  busy: boolean
  onDecide: (
    approve: boolean,
    note: string,
    changes: Record<string, string>
  ) => void
}) {
  const [mode, setMode] = useState<"view" | "edit" | "reject">("view")
  const [note, setNote] = useState("")
  const original = useMemo(
    () => argumentValues(event.data.arguments),
    [event.data.arguments]
  )
  const editable = useMemo(
    () =>
      Array.isArray(event.data.editable)
        ? (event.data.editable as unknown[]).filter(
            (k): k is string => typeof k === "string" && k in fieldLabels
          )
        : [],
    [event.data.editable]
  )
  const [values, setValues] = useState<Record<string, string>>(original)
  const changes = Object.fromEntries(
    editable.flatMap((k) =>
      (values[k] ?? "") !== (original[k] ?? "") ? [[k, values[k] ?? ""]] : []
    )
  )
  const changed = Object.keys(changes).length
  // Felder in fester Reihenfolge; beim Bearbeiten auch leere, die sich ändern lassen.
  const shown = Object.keys(fieldLabels).filter(
    (k) =>
      (original[k] ?? "").trim() !== "" ||
      (mode === "edit" && editable.includes(k))
  )
  const firstField = useRef<HTMLElement | null>(null)

  useEffect(() => {
    if (mode === "edit") firstField.current?.focus()
  }, [mode])

  return (
    <Card eyebrow={`Freigabe · ${text(event.data, "label")}`}>
      {shown.length > 0 ? (
        mode === "edit" ? (
          <div className="space-y-2.5">
            {shown.map((key, index) => {
              const id = `${event.id}-${key}`
              const value = values[key] ?? ""
              const ref = (el: HTMLElement | null) => {
                if (index === 0) firstField.current = el
              }
              const set = (v: string) =>
                setValues((prev) => ({ ...prev, [key]: v }))
              const locked = !editable.includes(key)
              return (
                <div key={key} className="space-y-1">
                  <label
                    htmlFor={id}
                    className="flex items-center gap-1.5 text-[12px] text-muted-foreground"
                  >
                    {fieldLabels[key]}
                    {(values[key] ?? "") !== (original[key] ?? "") && (
                      <span className="size-1.5 rounded-full bg-muted-foreground" />
                    )}
                  </label>
                  {locked ? (
                    <p id={id} className="text-[13px]">
                      {display(key, value)}
                    </p>
                  ) : choices[key] ? (
                    <select
                      id={id}
                      ref={ref}
                      value={value}
                      onChange={(e) => set(e.target.value)}
                      className={cn(fieldClass, "h-8 py-0")}
                    >
                      {Object.entries(choices[key]).map(([v, label]) => (
                        <option key={v} value={v}>
                          {label}
                        </option>
                      ))}
                    </select>
                  ) : longFields.has(key) ? (
                    <textarea
                      id={id}
                      ref={ref}
                      value={value}
                      maxLength={8000}
                      onChange={(e) => set(e.target.value)}
                      className={cn(
                        fieldClass,
                        "[field-sizing:content] max-h-60 min-h-20 resize-none"
                      )}
                    />
                  ) : (
                    <input
                      id={id}
                      ref={ref}
                      type={
                        key === "dueDate"
                          ? "date"
                          : key === "email"
                            ? "email"
                            : "text"
                      }
                      value={value}
                      maxLength={key === "dueDate" ? 10 : 500}
                      onChange={(e) => set(e.target.value)}
                      className={cn(fieldClass, "h-8 py-0")}
                    />
                  )}
                </div>
              )
            })}
          </div>
        ) : (
          <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-[13px]">
            {shown.map((key) => (
              <div key={key} className="contents">
                <dt className="text-muted-foreground">{fieldLabels[key]}</dt>
                <dd
                  className={cn(
                    "min-w-0",
                    longFields.has(key) ? "whitespace-pre-wrap" : "truncate",
                    changes[key] !== undefined && "font-medium"
                  )}
                >
                  {display(key, values[key] ?? "")}
                </dd>
              </div>
            ))}
          </dl>
        )
      ) : (
        <p className="text-sm leading-relaxed whitespace-pre-wrap">
          {text(event.data, "summary")}
        </p>
      )}
      {mode !== "edit" && (
        <details className="group text-[12px] text-muted-foreground">
          <summary className="cursor-pointer list-none hover:text-foreground">
            <span className="group-open:hidden">Rohdaten anzeigen</span>
            <span className="hidden group-open:inline">
              Rohdaten ausblenden
            </span>
          </summary>
          <pre className="mt-2 max-h-48 overflow-auto rounded-lg bg-muted/60 p-3 font-mono text-[11px] break-all whitespace-pre-wrap">
            {JSON.stringify(event.data.arguments ?? {}, null, 2)}
          </pre>
        </details>
      )}
      {open &&
        (mode === "reject" ? (
          <form
            className="space-y-2"
            onSubmit={(e) => {
              e.preventDefault()
              onDecide(false, note, {})
            }}
          >
            <input
              value={note}
              maxLength={1000}
              autoFocus
              aria-label="Grund für die Ablehnung"
              placeholder="Grund (optional), damit ich es besser mache"
              className="h-9 w-full rounded-full border bg-transparent px-3.5 text-[13px] outline-none placeholder:text-muted-foreground focus:border-ring/50"
              onChange={(e) => setNote(e.target.value)}
            />
            <div className="flex gap-2">
              <button
                type="submit"
                disabled={busy}
                className={cn(pill, "bg-foreground text-background")}
              >
                Ablehnen
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setMode("view")}
                className={cn(pill, "hover:bg-muted")}
              >
                Zurück
              </button>
            </div>
          </form>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => onDecide(true, "", changes)}
              className={cn(pill, "bg-foreground text-background")}
            >
              <CheckIcon aria-hidden className="size-3.5" />
              {changed > 0 ? "Geändert freigeben" : "Freigeben"}
            </button>
            {mode === "edit" ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setValues(original)
                  setMode("view")
                }}
                className={cn(pill, "hover:bg-muted")}
              >
                Änderungen verwerfen
              </button>
            ) : (
              <>
                {editable.length > 0 && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => setMode("edit")}
                    className={cn(pill, "hover:bg-muted")}
                  >
                    <PencilIcon aria-hidden className="size-3.5" />
                    Bearbeiten
                  </button>
                )}
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setMode("reject")}
                  className={cn(pill, "hover:bg-muted")}
                >
                  Ablehnen
                </button>
              </>
            )}
            {changed > 0 && mode === "view" && (
              <span className="text-[12px] text-muted-foreground">
                {changed === 1
                  ? "1 Feld geändert"
                  : `${changed} Felder geändert`}
              </span>
            )}
          </div>
        ))}
    </Card>
  )
}
