"use server"

import { api } from "@/lib/api"
import { submit } from "@/lib/submit"

import { isArchivable } from "./types"

/**
 * Archiviert oder holt mehrere Datensätze einer Datenbank-Ansicht zurück, nacheinander über die
 * Route des Objekts; bricht beim ersten Fehler ab.
 */
export async function archiveRecords(
  object: string,
  ids: string[],
  archive: boolean
): Promise<{ error?: string }> {
  if (!isArchivable(object) || ids.length === 0 || ids.length > 200)
    return { error: "Ungültige Auswahl." }
  const res = await submit({}, async () => {
    for (const id of ids) {
      await api(
        `/v1/${object}/${encodeURIComponent(id)}/${archive ? "archive" : "restore"}`,
        { method: "POST" }
      )
    }
  })
  return { error: res.error }
}
