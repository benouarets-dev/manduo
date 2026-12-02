"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  ApiError,
  type ReportingDashboard,
  type ReportingDashboardInput,
  type ReportingRange,
  type ReportingResult,
} from "@/lib/api"

type Outcome<T> = { ok: true; item: T } | { ok: false; error: string }

const messages: Record<string, string> = {
  stale:
    "Das Dashboard wurde zwischenzeitlich geändert. Bitte lade die Seite neu.",
  unknown_metric: "Diese Kennzahl gibt es nicht.",
  invalid_range: "Dieser Zeitraum wird nicht unterstützt.",
  invalid_dashboard:
    "Bitte prüfe Titel und Karten – eine Darstellung passt nicht zur Kennzahl.",
  not_found: "Das Dashboard wurde nicht gefunden.",
  forbidden: "Dafür fehlt dir die Berechtigung.",
}

async function attempt<T>(send: () => Promise<T>): Promise<Outcome<T>> {
  try {
    return { ok: true, item: await send() }
  } catch (error) {
    if (!(error instanceof ApiError)) {
      console.error(error)
      return { ok: false, error: "Die API ist nicht erreichbar." }
    }
    return {
      ok: false,
      error: messages[error.problem.code] ?? "Das hat nicht funktioniert.",
    }
  }
}

/** Wertet eine Kennzahl der festen Liste für eine Karte aus. */
export async function queryMetric(metric: string, range: ReportingRange) {
  const query = new URLSearchParams({ metric, range })
  return attempt(() => api<ReportingResult>(`/v1/reporting/query?${query}`))
}

export async function createDashboard(input: ReportingDashboardInput) {
  const res = await attempt(() =>
    api<ReportingDashboard>("/v1/reporting/dashboards", {
      method: "POST",
      body: input,
    })
  )
  if (res.ok) revalidatePath("/reporting")
  return res
}

export async function saveDashboard(
  id: string,
  input: ReportingDashboardInput
) {
  const res = await attempt(() =>
    api<ReportingDashboard>(
      `/v1/reporting/dashboards/${encodeURIComponent(id)}`,
      { method: "PUT", body: input }
    )
  )
  if (res.ok) revalidatePath("/reporting")
  return res
}

export async function deleteDashboard(id: string) {
  const res = await attempt(() =>
    api<void>(`/v1/reporting/dashboards/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
  if (res.ok) revalidatePath("/reporting")
  return res
}
