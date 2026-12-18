import { createContext } from "react"

import type { AssistantEvent, Session } from "./actions"
import { asRecord } from "./record-card"

export const working = (s?: Session["status"]) =>
  s === "queued" || s === "running"

/** Je Entwurf zeigt nur der jüngste Schritt die Karte; ältere Stände wären veraltet. */
export const LatestRecords = createContext<Set<string>>(new Set())

export function latestRecords(events: AssistantEvent[]) {
  const last = new Map<string, string>()
  for (const e of events) {
    const record = asRecord(e.data.record)
    if (record) last.set(record.id, e.id)
  }
  return new Set(last.values())
}

/** Ergebnis eines Schritts, das die offene Seite betrifft (für die Live-Aktualisierung). */
export function resultPath(e: AssistantEvent) {
  if (e.status !== "done") return ""
  const href = text(e.data, "href")
  return href.split(/[?#]/)[0]
}

/** Lässt den Inhaltsbereich kurz aufleuchten, wenn der Assistent ihn geändert hat. */
export function flashMain() {
  const main = document.getElementById("main-content")
  if (!main) return
  main.removeAttribute("data-assistant-flash")
  // Neustart der Animation erzwingen.
  void main.offsetWidth
  main.setAttribute("data-assistant-flash", "")
  window.setTimeout(() => main.removeAttribute("data-assistant-flash"), 1800)
}

export function merge(list: AssistantEvent[], incoming: AssistantEvent[]) {
  if (incoming.length === 0) return list
  const byID = new Map(list.map((e) => [e.id, e]))
  for (const e of incoming) byID.set(e.id, e)
  return [...byID.values()].sort((a, b) =>
    a.createdAt === b.createdAt
      ? a.id.localeCompare(b.id)
      : a.createdAt.localeCompare(b.createdAt)
  )
}

export function text(data: AssistantEvent["data"], key: string) {
  const v = data[key]
  return typeof v === "string" ? v : ""
}

export const time = new Intl.DateTimeFormat("de-DE", {
  hour: "2-digit",
  minute: "2-digit",
})

/** Nachrichten der Person stehen frei; alles, was der Assistent tut, läuft an einer Linie entlang. */
type Block =
  | { kind: "user"; event: AssistantEvent }
  | { kind: "rail"; events: AssistantEvent[] }

export function blocks(events: AssistantEvent[]): Block[] {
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

export function items(events: AssistantEvent[]): Item[] {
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
