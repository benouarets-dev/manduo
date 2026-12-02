"use client"

import * as React from "react"

import { queryMetric } from "@/components/reporting/actions"
import type { ReportingRange, ReportingResult } from "@/lib/api"

type State =
  | { status: "loading" }
  | { status: "ready"; result: ReportingResult }
  | { status: "error"; error: string }

type Outcome = Awaited<ReturnType<typeof queryMetric>>

// Gleiche Kennzahl und Zeitraum werden nur einmal abgefragt, auch wenn mehrere Karten sie zeigen.
const cache = new Map<string, Promise<Outcome>>()

function load(metric: string, range: ReportingRange, generation: number) {
  const key = `${generation}|${metric}|${range}`
  let pending = cache.get(key)
  if (!pending) {
    pending = queryMetric(metric, range)
    cache.set(key, pending)
    pending.then((res) => {
      if (!res.ok) cache.delete(key)
    })
  }
  return pending
}

/** Lädt das Ergebnis einer Karte; `generation` erzwingt beim Aktualisieren neue Werte. */
export function useMetric(
  metric: string,
  range: ReportingRange,
  generation: number
): State {
  const key = `${generation}|${metric}|${range}`
  const [state, setState] = React.useState<{ key: string; state: State }>({
    key,
    state: { status: "loading" },
  })
  React.useEffect(() => {
    let current = true
    load(metric, range, generation).then(
      (res) => {
        if (!current) return
        setState({
          key,
          state: res.ok
            ? { status: "ready", result: res.item }
            : { status: "error", error: res.error },
        })
      },
      () => {
        if (current) {
          setState({
            key,
            state: { status: "error", error: "Die API ist nicht erreichbar." },
          })
        }
      }
    )
    return () => {
      current = false
    }
  }, [key, metric, range, generation])
  return state.key === key ? state.state : { status: "loading" }
}
