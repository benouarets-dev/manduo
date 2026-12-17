import "server-only"

import type { DataObject } from "@/components/objects/actions"
import { api } from "@/lib/api"

import type { DbRecord, Property, ViewDef } from "./types"

/**
 * Ergänzt Datensätze um eigene Felder (Werte im Sammelabruf) und lädt die gespeicherten Ansichten
 * des Objekts. Systemeigenschaften liefert die Seite selbst.
 */
export async function loadDatabase(
  object: string,
  records: DbRecord[]
): Promise<{ records: DbRecord[]; custom: Property[]; views: ViewDef[] }> {
  const ids = records.map((r) => r.id).slice(0, 200)
  const [objects, values, views] = await Promise.all([
    api<{ items: DataObject[] }>("/v1/objects").catch(() => null),
    ids.length
      ? api<{ values: Record<string, Record<string, unknown>> }>(
          `/v1/objects/${object}/values?ids=${ids.join(",")}`
        ).catch(() => null)
      : null,
    api<{ items: ViewDef[] }>(`/v1/objects/${object}/views`).catch(() => null),
  ])
  const fields = objects?.items.find((o) => o.key === object)?.fields ?? []
  const custom: Property[] = fields
    .filter((f) => f.type !== "relation")
    .map((f) => ({
      key: `custom.${f.key}`,
      name: f.name,
      type: f.type as Property["type"],
      options: f.options,
      custom: true,
    }))
  const merged = records.map((r) => {
    const v = values?.values[r.id]
    if (!v) return r
    const props = { ...r.props }
    for (const [key, value] of Object.entries(v)) props[`custom.${key}`] = value
    return { ...r, props }
  })
  return {
    records: merged,
    custom,
    views: (views?.items ?? []).map((v) => ({ ...v, config: v.config ?? {} })),
  }
}
