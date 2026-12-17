import "server-only"

import type { DataObject } from "@/components/objects/actions"
import { api } from "@/lib/api"

import { queryRecords } from "./query"
import type { DbRecord, Property, ViewDef } from "./types"

/**
 * Lädt alles für eine Datenbank-Ansicht: Eigenschaften (System und eigene Felder) aus dem
 * Objektkatalog, die ersten Datensätze vom Server und die gespeicherten Ansichten.
 */
export async function loadDatabase(object: string): Promise<{
  records: DbRecord[]
  total: number
  properties: Property[]
  views: ViewDef[]
}> {
  const [objects, page, views] = await Promise.all([
    api<{ items: DataObject[] }>("/v1/objects").catch(() => null),
    queryRecords(object, {}),
    api<{ items: ViewDef[] }>(`/v1/objects/${object}/views`).catch(() => null),
  ])
  const meta = objects?.items.find((o) => o.key === object)
  const properties: Property[] = [
    ...(meta?.system ?? []).map((f) => ({
      key: f.key,
      name: f.name,
      type: f.type as Property["type"],
      options: f.options,
      labels: f.labels,
    })),
    ...(meta?.fields ?? [])
      .filter((f) => f.type !== "relation")
      .map((f) => ({
        key: `custom.${f.key}`,
        name: f.name,
        type: f.type as Property["type"],
        options: f.options,
        custom: true,
      })),
  ]
  return {
    records: page?.items ?? [],
    total: page?.total ?? 0,
    properties,
    views: (views?.items ?? []).map((v) => ({ ...v, config: v.config ?? {} })),
  }
}
