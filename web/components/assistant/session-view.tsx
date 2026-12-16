"use client"

import {
  ArrowUpIcon,
  CheckIcon,
  CircleAlertIcon,
  CircleHelpIcon,
  ExternalLinkIcon,
  FileTextIcon,
  SearchIcon,
  ShieldCheckIcon,
  SparklesIcon,
  SquareIcon,
  XIcon,
} from "lucide-react"
import Link from "next/link"
import { usePathname } from "next/navigation"
import { useEffect, useMemo, useRef, useState, useTransition } from "react"
import { toast } from "sonner"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { Textarea } from "@/components/ui/textarea"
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

/** Live-Ansicht eines Auftrags: Protokoll, Fragen, Freigaben und Eingabe. */
export function SessionView({
  initial,
  onStarted,
  onSession,
  className,
}: {
  initial: Detail | null
  /** Meldet die ID eines neu gestarteten Auftrags. */
  onStarted?: (id: string) => void
  /** Meldet jeden neuen Stand des Auftrags, etwa für Titel und Status im Panel. */
  onSession?: (session: Session) => void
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
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 160) {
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

  const lastMessage = useMemo(
    () => [...events].reverse().find((e) => e.kind === "message"),
    [events]
  )

  return (
    <div className={cn("flex min-h-0 flex-col", className)}>
      <div
        ref={scroller}
        className="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-4"
        aria-live="polite"
      >
        {!session && events.length === 0 && <Intro />}
        {events.map((event) => (
          <EventItem
            key={event.id}
            event={event}
            session={session}
            busy={pending}
            onAnswer={(answer) =>
              session && update(answerAssistant(session.id, answer))
            }
            onDecide={(approve, note) =>
              session && update(decideAssistant(session.id, approve, note))
            }
            final={event.id === lastMessage?.id && session?.status === "idle"}
          />
        ))}
        {working(session?.status) && (
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner className="size-4" />
            Arbeitet …
          </div>
        )}
        {session?.status === "failed" && session.error && (
          <p role="alert" className="text-sm text-destructive">
            {session.error}
          </p>
        )}
      </div>

      <div className="border-t bg-background p-3">
        {session && !canWrite ? (
          <div className="flex items-center justify-between gap-2 text-sm">
            <span className="text-muted-foreground">
              {session.status === "waiting_input"
                ? "Der Assistent wartet auf deine Antwort."
                : session.status === "waiting_approval"
                  ? "Der Assistent wartet auf deine Freigabe."
                  : "Du kannst zuschauen oder abbrechen."}
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={pending}
              onClick={() => update(cancelAssistant(session.id))}
            >
              <SquareIcon aria-hidden /> Abbrechen
            </Button>
          </div>
        ) : (
          <form
            className="flex items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              submit()
            }}
          >
            <Textarea
              value={draft}
              rows={2}
              maxLength={8000}
              aria-label="Auftrag an den KI-Assistenten"
              placeholder={
                session
                  ? "Weiter mit einer Rückmeldung oder neuen Aufgabe …"
                  : "Was soll ich erledigen? Etwa: Erstelle einen Rechnungsentwurf für …"
              }
              className="max-h-40 min-h-10 resize-none"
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
            <Button
              type="submit"
              size="icon"
              aria-label="Senden"
              disabled={pending || !draft.trim()}
            >
              {pending ? <Spinner /> : <ArrowUpIcon aria-hidden />}
            </Button>
          </form>
        )}
      </div>
    </div>
  )
}

function Intro() {
  return (
    <div className="space-y-3 rounded-lg border border-dashed p-4 text-sm">
      <p className="flex items-center gap-2 font-medium">
        <SparklesIcon aria-hidden className="size-4" /> Was der Assistent
        übernimmt
      </p>
      <ul className="list-disc space-y-1 pl-5 text-muted-foreground">
        <li>Sucht Kunden, Projekte, Angebote, Rechnungen und Tickets.</li>
        <li>Legt Rechnungs- und Angebotsentwürfe an.</li>
        <li>Fragt nach, wenn etwas unklar ist.</li>
        <li>
          Holt deine Freigabe ein, bevor er Notizen, Aufgaben oder Kunden
          anlegt.
        </li>
      </ul>
      <p className="text-muted-foreground">
        Festsetzen, Versenden und Löschen bleiben immer bei dir. Du kannst jeden
        Schritt live mitverfolgen.
      </p>
    </div>
  )
}

function EventItem({
  event,
  session,
  busy,
  onAnswer,
  onDecide,
  final,
}: {
  event: AssistantEvent
  session: Session | null
  busy: boolean
  onAnswer: (answer: string) => void
  onDecide: (approve: boolean, note: string) => void
  final: boolean
}) {
  const data = event.data
  switch (event.kind) {
    case "user":
      return (
        <div className="ml-8 rounded-lg bg-primary px-3 py-2 text-sm whitespace-pre-wrap text-primary-foreground">
          {text(data, "text")}
        </div>
      )
    case "message":
      return (
        <div
          className={cn(
            "mr-4 flex gap-2 text-sm",
            final && "rounded-lg border bg-muted/40 p-3"
          )}
        >
          <SparklesIcon
            aria-hidden
            className="mt-0.5 size-4 shrink-0 text-kumo-brand"
          />
          <p className="min-w-0 whitespace-pre-wrap">{text(data, "text")}</p>
        </div>
      )
    case "tool":
      return <ToolItem event={event} />
    case "question":
      return (
        <QuestionCard
          event={event}
          open={
            event.status === "pending" && session?.status === "waiting_input"
          }
          busy={busy}
          onAnswer={onAnswer}
        />
      )
    case "approval":
      return (
        <ApprovalCard
          event={event}
          open={
            event.status === "pending" && session?.status === "waiting_approval"
          }
          busy={busy}
          onDecide={onDecide}
        />
      )
    default:
      return (
        <p
          className={cn(
            "text-center text-xs",
            event.status === "failed"
              ? "text-destructive"
              : "text-muted-foreground"
          )}
        >
          {text(data, "text")}
        </p>
      )
  }
}

function ToolItem({ event }: { event: AssistantEvent }) {
  const data = event.data
  const draft = text(data, "kind") === "draft"
  const href = text(data, "href")
  const Icon = draft ? FileTextIcon : SearchIcon
  return (
    <div className="flex items-start gap-2 rounded-md border px-3 py-2 text-sm">
      <span className="mt-0.5 shrink-0">
        {event.status === "running" ? (
          <Spinner className="size-4" />
        ) : event.status === "failed" ? (
          <CircleAlertIcon aria-hidden className="size-4 text-destructive" />
        ) : event.status === "cancelled" ? (
          <XIcon aria-hidden className="size-4 text-muted-foreground" />
        ) : (
          <Icon aria-hidden className="size-4 text-muted-foreground" />
        )}
      </span>
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-x-2">
          <span className="font-medium">{text(data, "label")}</span>
          {draft && <Badge variant="secondary">Entwurf</Badge>}
        </p>
        {text(data, "summary") &&
          text(data, "summary") !== text(data, "label") && (
            <p className="truncate text-muted-foreground">
              {text(data, "summary")}
            </p>
          )}
        {text(data, "error") && (
          <p className="text-destructive">{text(data, "error")}</p>
        )}
      </div>
      {href && (
        <Button
          size="sm"
          variant="outline"
          nativeButton={false}
          render={<Link href={href} />}
        >
          {text(data, "linkLabel") || "Öffnen"}
          <ExternalLinkIcon aria-hidden />
        </Button>
      )}
    </div>
  )
}

function QuestionCard({
  event,
  open,
  busy,
  onAnswer,
}: {
  event: AssistantEvent
  open: boolean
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
    <div
      className={cn(
        "space-y-2 rounded-lg border p-3 text-sm",
        open && "border-amber-500/60 bg-amber-50/60 dark:bg-amber-950/30"
      )}
    >
      <p className="flex items-start gap-2 font-medium">
        <CircleHelpIcon aria-hidden className="mt-0.5 size-4 shrink-0" />
        {text(event.data, "question")}
      </p>
      {event.status === "answered" && (
        <p className="pl-6 text-muted-foreground">
          Deine Antwort: {text(event.data, "answer")}
        </p>
      )}
      {open && (
        <div className="space-y-2 pl-6">
          {options.length > 0 && (
            <div className="flex flex-wrap gap-2">
              {options.map((option) => (
                <Button
                  key={option}
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => onAnswer(option)}
                >
                  {option}
                </Button>
              ))}
            </div>
          )}
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              if (answer.trim()) onAnswer(answer.trim())
            }}
          >
            <Textarea
              rows={1}
              value={answer}
              maxLength={4000}
              aria-label="Antwort"
              placeholder="Eigene Antwort …"
              className="min-h-9 resize-none"
              onChange={(e) => setAnswer(e.target.value)}
            />
            <Button type="submit" size="sm" disabled={busy || !answer.trim()}>
              Antworten
            </Button>
          </form>
        </div>
      )}
    </div>
  )
}

const approvalStatus: Record<string, string> = {
  approved: "Freigegeben, wird ausgeführt",
  done: "Freigegeben und ausgeführt",
  failed: "Freigegeben, aber fehlgeschlagen",
  rejected: "Abgelehnt",
  cancelled: "Abgebrochen",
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
  const [note, setNote] = useState("")
  const href = text(event.data, "href")
  return (
    <div
      className={cn(
        "space-y-2 rounded-lg border p-3 text-sm",
        open && "border-amber-500/60 bg-amber-50/60 dark:bg-amber-950/30"
      )}
    >
      <div className="flex flex-wrap items-center gap-2">
        <ShieldCheckIcon aria-hidden className="size-4 shrink-0" />
        <span className="font-medium">
          {open ? "Freigabe nötig: " : ""}
          {text(event.data, "label")}
        </span>
        {!open && approvalStatus[event.status] && (
          <Badge
            variant={
              event.status === "rejected" || event.status === "failed"
                ? "destructive"
                : event.status === "cancelled"
                  ? "secondary"
                  : "success"
            }
          >
            {event.status === "done" && <CheckIcon aria-hidden />}
            {approvalStatus[event.status]}
          </Badge>
        )}
      </div>
      <p className="pl-6 whitespace-pre-wrap">{text(event.data, "summary")}</p>
      {text(event.data, "error") && (
        <p className="pl-6 text-destructive">{text(event.data, "error")}</p>
      )}
      <details className="pl-6">
        <summary className="cursor-pointer text-xs text-muted-foreground">
          Genaue Angaben
        </summary>
        <pre className="mt-1 max-h-48 overflow-auto rounded bg-muted p-2 font-mono text-xs break-all whitespace-pre-wrap">
          {JSON.stringify(event.data.arguments ?? {}, null, 2)}
        </pre>
      </details>
      {href && (
        <div className="pl-6">
          <Button
            size="sm"
            variant="outline"
            nativeButton={false}
            render={<Link href={href} />}
          >
            {text(event.data, "linkLabel") || "Öffnen"}
            <ExternalLinkIcon aria-hidden />
          </Button>
        </div>
      )}
      {open && (
        <div className="space-y-2 pl-6">
          <Textarea
            rows={1}
            value={note}
            maxLength={1000}
            aria-label="Hinweis zur Ablehnung"
            placeholder="Optional: Hinweis, falls du ablehnst"
            className="min-h-9 resize-none"
            onChange={(e) => setNote(e.target.value)}
          />
          <div className="flex gap-2">
            <Button
              size="sm"
              disabled={busy}
              onClick={() => onDecide(true, "")}
            >
              <CheckIcon aria-hidden /> Freigeben
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => onDecide(false, note)}
            >
              <XIcon aria-hidden /> Ablehnen
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}
