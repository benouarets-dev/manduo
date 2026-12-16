"use client"

import { ArrowRightIcon, ArrowUpIcon, SquareIcon } from "lucide-react"
import Link from "next/link"
import { usePathname } from "next/navigation"
import { useEffect, useMemo, useRef, useState, useTransition } from "react"
import { toast } from "sonner"

import { Spinner } from "@/components/ui/spinner"
import { cn } from "cn"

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

const working = (s?: Session["status"]) => s === "queued" || s === "running"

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

const suggestions = [
  "Erstelle einen Rechnungsentwurf aus den offenen Projektzeiten.",
  "Bereite einen Angebotsentwurf für einen Kunden vor.",
  "Welche Tickets brauchen heute eine Antwort?",
]

/** Live-Ansicht eines Auftrags: Arbeitsspur, Fragen, Freigaben und Eingabe. */
export function SessionView({
  initial,
  onStarted,
  onSession,
  footnote,
  className,
}: {
  initial: Detail | null
  /** Meldet die ID eines neu gestarteten Auftrags. */
  onStarted?: (id: string) => void
  /** Meldet jeden neuen Stand des Auftrags, etwa für Titel und Status im Panel. */
  onSession?: (session: Session) => void
  /** Leise Zeile unter der Eingabe, etwa der Monatsverbrauch. */
  footnote?: React.ReactNode
  className?: string
}) {
  const pathname = usePathname()
  const [session, setSession] = useState<Session | null>(
    initial?.session ?? null
  )
  const [events, setEvents] = useState<AssistantEvent[]>(initial?.events ?? [])
  const [draft, setDraft] = useState("")
  const [pending, startTransition] = useTransition()
  const scroller = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLTextAreaElement>(null)
  const sessionID = session?.id
  const revRef = useRef(0)

  useEffect(() => {
    revRef.current = Math.max(0, ...events.map((e) => e.rev))
  }, [events])

  useEffect(() => {
    if (session) onSession?.(session)
  }, [session, onSession])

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
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 200) {
      el.scrollTo({ top: el.scrollHeight, behavior: "smooth" })
    }
  }, [events, session?.status])

  const canWrite =
    !session || ["idle", "failed", "cancelled"].includes(session.status)

  function submit() {
    const message = draft.trim()
    if (!message || pending) return
    startTransition(async () => {
      const result = session
        ? await sendAssistantMessage(session.id, message, pathname)
        : await startAssistant(message, pathname)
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
  const stepRunning = events.some(
    (e) => e.kind === "tool" && e.status === "running"
  )

  return (
    <div className={cn("flex min-h-0 flex-col", className)}>
      <div
        ref={scroller}
        className="min-h-0 flex-1 overflow-y-auto px-5 py-6"
        aria-live="polite"
      >
        {!session && events.length === 0 ? (
          <Intro
            onPick={(prompt) => {
              setDraft(prompt)
              input.current?.focus()
            }}
          />
        ) : (
          <div className="space-y-5">
            {grouped.map((block, index) =>
              block.kind === "user" ? (
                <Bubble key={block.event.id}>
                  {text(block.event.data, "text")}
                </Bubble>
              ) : (
                <Rail
                  key={block.events[0].id}
                  events={block.events}
                  session={session}
                  busy={pending}
                  thinking={
                    index === grouped.length - 1 &&
                    working(session?.status) &&
                    !stepRunning
                  }
                  onAnswer={(answer) =>
                    session && update(answerAssistant(session.id, answer))
                  }
                  onDecide={(approve, note) =>
                    session &&
                    update(decideAssistant(session.id, approve, note))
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
            {session?.status === "failed" && session.error && (
              <p role="alert" className="text-[13px] text-destructive">
                {session.error}
              </p>
            )}
          </div>
        )}
      </div>

      <div className="px-3 pt-1 pb-3">
        <div className="rounded-2xl border bg-background shadow-xs transition-shadow focus-within:border-ring/50 focus-within:ring-3 focus-within:ring-ring/15">
          {session && !canWrite ? (
            <div className="flex items-center gap-3 py-2 pr-2 pl-4 text-[13px] text-muted-foreground">
              <span className="flex-1">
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
              className="flex items-end gap-2 p-2 pl-4"
              onSubmit={(e) => {
                e.preventDefault()
                submit()
              }}
            >
              <textarea
                ref={input}
                value={draft}
                rows={1}
                maxLength={8000}
                aria-label="Auftrag an den KI-Assistenten"
                placeholder={
                  session
                    ? "Antworten oder weitermachen …"
                    : "Was soll ich erledigen?"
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
                    submit()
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

function Intro({ onPick }: { onPick: (prompt: string) => void }) {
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

function Bubble({ children }: { children: React.ReactNode }) {
  return (
    <div className="ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-md bg-muted px-3.5 py-2 text-sm whitespace-pre-wrap">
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
  onAnswer,
  onDecide,
}: {
  events: AssistantEvent[]
  session: Session | null
  busy: boolean
  thinking: boolean
  onAnswer: (answer: string) => void
  onDecide: (approve: boolean, note: string) => void
}) {
  return (
    <ol className="relative space-y-3 pl-5 before:absolute before:top-2 before:bottom-2 before:left-[3px] before:w-px before:bg-border">
      {events.map((event) => (
        <RailItem
          key={event.id}
          event={event}
          session={session}
          busy={busy}
          onAnswer={onAnswer}
          onDecide={onDecide}
        />
      ))}
      {thinking && (
        <li className="relative text-[13px] leading-5 text-muted-foreground">
          <Dot className="bg-kumo-brand motion-safe:animate-pulse" />
          Denkt nach …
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

const approvalNote: Record<string, string> = {
  approved: "freigegeben",
  done: "freigegeben",
  failed: "fehlgeschlagen",
  rejected: "abgelehnt",
  cancelled: "abgebrochen",
}

function Step({ event }: { event: AssistantEvent }) {
  const data = event.data
  const href = text(data, "href")
  const summary = text(data, "summary")
  const label = text(data, "label")
  const failed = event.status === "failed" || event.status === "rejected"
  const detail =
    event.kind === "approval"
      ? approvalNote[event.status]
      : summary.startsWith(label + ": ")
        ? summary.slice(label.length + 2)
        : ""
  return (
    <li className="relative text-[13px] leading-5">
      <Dot
        className={
          event.status === "running"
            ? "bg-kumo-brand motion-safe:animate-pulse"
            : failed
              ? "bg-destructive"
              : event.status === "cancelled"
                ? "bg-muted-foreground/30"
                : "bg-muted-foreground/50"
        }
      />
      <span
        className={
          event.status === "running"
            ? "text-foreground"
            : "text-muted-foreground"
        }
      >
        {label}
      </span>
      {detail && <span className="text-muted-foreground/70"> · {detail}</span>}
      {href && (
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
    </li>
  )
}

function RailItem({
  event,
  session,
  busy,
  onAnswer,
  onDecide,
}: {
  event: AssistantEvent
  session: Session | null
  busy: boolean
  onAnswer: (answer: string) => void
  onDecide: (approve: boolean, note: string) => void
}) {
  const data = event.data
  const open = event.status === "pending"
  switch (event.kind) {
    case "tool":
      return <Step event={event} />
    case "message":
      return (
        <li className="text-sm leading-relaxed whitespace-pre-wrap">
          {text(data, "text")}
        </li>
      )
    case "question":
      if (open && session?.status === "waiting_input") {
        return (
          <li className="relative">
            <Dot className="bg-amber-500" />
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
          <Dot className="bg-amber-500" />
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

function Card({
  eyebrow,
  children,
}: {
  eyebrow: string
  children: React.ReactNode
}) {
  return (
    <section className="space-y-3 rounded-2xl border bg-card p-4 shadow-xs">
      <p className="text-[12px] font-medium text-amber-700 dark:text-amber-400">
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
        className="flex items-center gap-2 rounded-full border py-1 pr-1 pl-3.5 focus-within:border-ring/50"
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

function ApprovalCard({
  event,
  open,
  busy,
  onDecide,
}: {
  event: AssistantEvent
  open: boolean
  busy: boolean
  onDecide: (approve: boolean, note: string) => void
}) {
  const [rejecting, setRejecting] = useState(false)
  const [note, setNote] = useState("")
  return (
    <Card eyebrow={`Freigabe · ${text(event.data, "label")}`}>
      <p className="text-sm leading-relaxed whitespace-pre-wrap">
        {text(event.data, "summary")}
      </p>
      <details className="group text-[12px] text-muted-foreground">
        <summary className="cursor-pointer list-none hover:text-foreground">
          <span className="group-open:hidden">Details anzeigen</span>
          <span className="hidden group-open:inline">Details ausblenden</span>
        </summary>
        <pre className="mt-2 max-h-48 overflow-auto rounded-lg bg-muted/60 p-3 font-mono text-[11px] break-all whitespace-pre-wrap">
          {JSON.stringify(event.data.arguments ?? {}, null, 2)}
        </pre>
      </details>
      {open &&
        (rejecting ? (
          <form
            className="space-y-2"
            onSubmit={(e) => {
              e.preventDefault()
              onDecide(false, note)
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
                onClick={() => setRejecting(false)}
                className={cn(pill, "hover:bg-muted")}
              >
                Zurück
              </button>
            </div>
          </form>
        ) : (
          <div className="flex gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => onDecide(true, "")}
              className={cn(pill, "bg-foreground text-background")}
            >
              Freigeben
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => setRejecting(true)}
              className={cn(pill, "hover:bg-muted")}
            >
              Ablehnen
            </button>
          </div>
        ))}
    </Card>
  )
}
