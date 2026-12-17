"use server"

import { api, ApiError } from "@/lib/api"

import type { ViewConfig, ViewDef } from "./types"

type Result<T> = { ok: true; data: T } | { ok: false; error: string }

async function call<T>(send: () => Promise<T>): Promise<Result<T>> {
  try {
    return { ok: true, data: await send() }
  } catch (error) {
    if (error instanceof ApiError) {
      const { errors } = error.problem
      return {
        ok: false,
        error:
          (errors && Object.values(errors)[0]) ?? "Das hat nicht funktioniert.",
      }
    }
    console.error(error)
    return { ok: false, error: "Die API ist nicht erreichbar." }
  }
}

const base = (object: string) =>
  `/v1/objects/${encodeURIComponent(object)}/views`

export async function createView(
  object: string,
  view: { name: string; layout: ViewDef["layout"]; config: ViewConfig }
) {
  return call(() => api<ViewDef>(base(object), { method: "POST", body: view }))
}

export async function saveView(object: string, view: ViewDef) {
  return call(() =>
    api<ViewDef>(`${base(object)}/${encodeURIComponent(view.id)}`, {
      method: "PUT",
      body: { name: view.name, layout: view.layout, config: view.config },
    })
  )
}

export async function deleteView(object: string, id: string) {
  return call(() =>
    api<null>(`${base(object)}/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}
