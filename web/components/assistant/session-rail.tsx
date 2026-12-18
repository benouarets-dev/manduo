"use client"

import { ArrowRightIcon, ChevronRightIcon } from "lucide-react"
import Link from "next/link"
import { use, useMemo, useState } from "react"

import { cn } from "cn"

import type { AssistantEvent, Session } from "./actions"
import { ApprovalCard } from "./approval-card"
import { AssistantMarkdown } from "./markdown"
import { asChanges, asRecord, ChangeList, RecordCard } from "./record-card"
import { CopyButton, QuestionCard } from "./session-cards"
import { items, LatestRecords, text, time } from "./session-helpers"

export function Intro({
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

export function Bubble({
  children,
  at,
}: {
  children: React.ReactNode
  at: string
}) {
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
export function Rail({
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
