"use server"

import { api } from "@/lib/api"

import type { DbRecord, ViewConfig } from "./types"

export type RecordPage = { items: DbRecord[]; total: number }

/** Datensätze einer Ansicht vom Server: Suche, Filter und Sortierung laufen in SQL. */
export async function queryRecords(
  object: string,
  config: Pick<ViewConfig, "search" | "filters" | "sorts">,
  offset = 0
): Promise<RecordPage | null> {
  try {
    return await api<RecordPage>(
      `/v1/objects/${encodeURIComponent(object)}/records/query`,
      {
        method: "POST",
        body: {
          search: config.search ?? "",
          filters: (config.filters ?? []).map((f) => ({
            field: f.field,
            op: f.op,
            value: f.value ?? "",
          })),
          sorts: config.sorts ?? [],
          limit: 200,
          offset,
        },
      }
    )
  } catch (error) {
    console.error(error)
    return null
  }
}
