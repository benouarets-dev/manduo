"use client"

import { ArrowUpIcon, CheckIcon, CopyIcon } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"

import { cn } from "cn"

import type { AssistantEvent } from "./actions"
import { text } from "./session-helpers"

export function CopyButton({ value }: { value: string }) {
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

export function Card({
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

export const pill =
  "inline-flex h-8 items-center gap-1.5 rounded-full px-3.5 text-[13px] font-medium transition-colors focus-visible:ring-3 focus-visible:ring-ring/30 focus-visible:outline-none disabled:opacity-50"

export function QuestionCard({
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
