"use server"

import { revalidatePath } from "next/cache"

import { api, ApiError, type Schemas } from "@/lib/api"

type Result<T> =
  | { ok: true; data: T }
  | { ok: false; error: string; errors?: Record<string, string> }

const messages: Record<string, string> = {
  forbidden: "Dafür fehlt dir die Berechtigung.",
  not_found: "Der Flow existiert nicht mehr.",
  version_stale:
    "Der Flow wurde zwischenzeitlich geändert. Lade die Seite neu, bevor du speicherst.",
  validation_failed: "Bitte prüfe die markierten Angaben.",
}

async function call<T>(send: () => Promise<T>): Promise<Result<T>> {
  try {
    return { ok: true, data: await send() }
  } catch (error) {
    if (!(error instanceof ApiError)) {
      console.error(error)
      return { ok: false, error: "Die API ist nicht erreichbar." }
    }
    const { code, errors } = error.problem
    return {
      ok: false,
      error: messages[code] ?? "Das hat nicht funktioniert.",
      errors: errors ?? undefined,
    }
  }
}

function refreshPaths(id?: string) {
  revalidatePath("/automations")
  if (id) revalidatePath(`/automations/${id}`)
}

export async function saveAutomation(
  id: string | null,
  input: Schemas["AutomationInput"]
) {
  const result = await call(() =>
    api<Schemas["AutomationSaved"]>(
      id ? `/v1/automations/${encodeURIComponent(id)}` : "/v1/automations",
      { method: id ? "PUT" : "POST", body: input }
    )
  )
  if (result.ok) refreshPaths(result.data.flow.id)
  return result
}

export async function setAutomationActive(id: string, active: boolean) {
  const result = await call(() =>
    api<Schemas["Automation"]>(
      `/v1/automations/${encodeURIComponent(id)}/${active ? "activate" : "deactivate"}`,
      { method: "POST" }
    )
  )
  if (result.ok) refreshPaths(id)
  return result
}

export async function deleteAutomation(id: string) {
  const result = await call(() =>
    api(`/v1/automations/${encodeURIComponent(id)}`, { method: "DELETE" })
  )
  if (result.ok) revalidatePath("/automations")
  return result
}

export async function rotateAutomationCredentials(id: string) {
  const result = await call(() =>
    api<Schemas["AutomationSaved"]>(
      `/v1/automations/${encodeURIComponent(id)}/credentials`,
      { method: "POST" }
    )
  )
  if (result.ok) refreshPaths(id)
  return result
}

export async function runAutomation(id: string, source: string) {
  let input: unknown = {}
  if (source.trim()) {
    try {
      input = JSON.parse(source)
    } catch {
      return {
        ok: false as const,
        error: "Die Eingabe ist kein gültiges JSON.",
      }
    }
  }
  if (typeof input !== "object" || input === null || Array.isArray(input)) {
    return {
      ok: false as const,
      error: "Die Eingabe muss ein JSON-Objekt sein.",
    }
  }
  const result = await call(() =>
    api<Schemas["AutomationRun"]>(
      `/v1/automations/${encodeURIComponent(id)}/run`,
      { method: "POST", body: { input } }
    )
  )
  if (result.ok) refreshPaths(id)
  return result
}

export async function getAutomationRun(id: string) {
  return call(() =>
    api<Schemas["AutomationRun"]>(
      `/v1/automation-runs/${encodeURIComponent(id)}`
    )
  )
}

export async function retryAutomationRun(flow: string, id: string) {
  const result = await call(() =>
    api<Schemas["AutomationRun"]>(
      `/v1/automation-runs/${encodeURIComponent(id)}/retry`,
      { method: "POST" }
    )
  )
  if (result.ok) refreshPaths(flow)
  return result
}

export async function cancelAutomationRun(flow: string, id: string) {
  const result = await call(() =>
    api<Schemas["AutomationRun"]>(
      `/v1/automation-runs/${encodeURIComponent(id)}/cancel`,
      { method: "POST" }
    )
  )
  if (result.ok) refreshPaths(flow)
  return result
}

export type LookupItem = Schemas["AutomationLookupItem"]

/** Sucht Einträge für Auswahllisten oder löst mit `ids` gespeicherte Werte in Namen auf. */
export async function lookupAutomationItems(
  kind: string,
  search: string,
  ids?: string[]
) {
  const query = new URLSearchParams()
  if (search.trim()) query.set("search", search.trim().slice(0, 100))
  if (ids?.length) query.set("ids", ids.join(","))
  return call(async () => {
    const { items } = await api<{ items: LookupItem[] }>(
      `/v1/automation-lookups/${encodeURIComponent(kind)}?${query}`
    )
    return items
  })
}
