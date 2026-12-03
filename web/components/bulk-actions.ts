"use server"

import { api } from "@/lib/api"
import { submit } from "@/lib/submit"

const entities = [
  "customers",
  "articles",
  "documents",
  "projects",
  "tickets",
] as const
export type BulkEntity = (typeof entities)[number]

/** Archiviert oder holt mehrere Einträge zurück; bricht beim ersten Fehler ab. */
export async function bulkArchive(
  entity: BulkEntity,
  ids: string[],
  archive: boolean
) {
  if (!entities.includes(entity) || ids.length === 0 || ids.length > 200)
    return { error: "Ungültige Auswahl." }
  return submit({}, async () => {
    for (const id of ids) {
      await api(
        `/v1/${entity}/${encodeURIComponent(id)}/${archive ? "archive" : "restore"}`,
        { method: "POST" }
      )
    }
  })
}
