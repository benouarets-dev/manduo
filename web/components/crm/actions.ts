"use server"

import { revalidatePath } from "next/cache"

import { api, type Schemas } from "@/lib/api"
import { submit } from "@/lib/submit"

export async function importCrmPackage(source: string) {
  let manifest: unknown
  try {
    manifest = JSON.parse(source)
  } catch {
    return {
      error: "Bitte eine gültige JSON-Datei oder JSON-Definition angeben.",
    }
  }
  return submit({}, async () => {
    await api("/v1/crm/packages", { method: "POST", body: manifest })
    revalidatePath("/crm")
    revalidatePath("/integrations")
  })
}

export async function installCrmPlugin(key: string) {
  return submit({}, async () => {
    await api(`/v1/crm/plugins/${encodeURIComponent(key)}`, { method: "POST" })
    revalidatePath("/crm")
    revalidatePath("/integrations")
    revalidatePath("/settings")
  })
}

export async function saveCrmRecord(
  table: string,
  record: string | null,
  input: Schemas["CRMRecordInput"]
) {
  return submit({}, async () => {
    const path = `/v1/crm/tables/${encodeURIComponent(table)}/records`
    await api(record ? `${path}/${encodeURIComponent(record)}` : path, {
      method: record ? "PUT" : "POST",
      body: input,
    })
    revalidatePath(`/crm/${table}`)
    revalidatePath("/customers/[id]", "page")
  })
}

export async function deleteCrmRecord(table: string, record: string) {
  return submit({}, async () => {
    await api(
      `/v1/crm/tables/${encodeURIComponent(table)}/records/${encodeURIComponent(record)}`,
      { method: "DELETE" }
    )
    revalidatePath(`/crm/${table}`)
    revalidatePath("/customers/[id]", "page")
  })
}

export async function searchCrmChoices(table: string, search: string) {
  let items: Schemas["CRMChoice"][] = []
  const result = await submit(
    {},
    async () => {
      const query = new URLSearchParams({ limit: "25", search })
      items = await api<Schemas["CRMChoice"][]>(
        `/v1/crm/tables/${encodeURIComponent(table)}/choices?${query}`
      )
    },
    {},
    { refreshOnSuccess: false }
  )
  return { items, error: result.error }
}
