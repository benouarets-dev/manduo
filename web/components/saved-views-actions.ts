"use server"

import { api } from "@/lib/api"
import { submit } from "@/lib/submit"

export type SavedView = {
  id: string
  list: string
  name: string
  query: string
}

/** Gespeicherte Ansichten einer Liste; null, wo es sie nicht gibt (etwa im Kundenportal). */
export async function listSavedViews(
  list: string
): Promise<SavedView[] | null> {
  try {
    const res = await api<{ items: SavedView[] }>(
      `/v1/saved-views?list=${encodeURIComponent(list)}`
    )
    return res.items
  } catch {
    return null
  }
}

export async function createSavedView(
  list: string,
  name: string,
  query: string
) {
  return submit(
    {},
    () =>
      api("/v1/saved-views", { method: "POST", body: { list, name, query } }),
    { name },
    { refreshOnSuccess: false }
  )
}

export async function deleteSavedView(id: string) {
  return submit(
    {},
    () =>
      api(`/v1/saved-views/${encodeURIComponent(id)}`, { method: "DELETE" }),
    {},
    { refreshOnSuccess: false }
  )
}
