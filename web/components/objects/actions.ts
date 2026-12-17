"use server"

import { revalidatePath } from "next/cache"

import { api, ApiError, type Schemas } from "@/lib/api"

export type DataObject = Schemas["DataObject"]
export type ObjectField = Schemas["ObjectField"]
export type TenantApp = Schemas["TenantApp"]
export type ObjectValues = Record<string, unknown>

export type Result<T> =
  | { ok: true; data: T }
  | { ok: false; error: string; errors?: Record<string, string> }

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
      error:
        (errors && Object.values(errors)[0]) ??
        (code === "forbidden"
          ? "Dafür fehlt dir die Berechtigung."
          : "Das hat nicht funktioniert."),
      errors: errors ?? undefined,
    }
  }
}

const enc = encodeURIComponent

export async function setAppEnabled(key: string, enabled: boolean) {
  const result = await call(() =>
    api<TenantApp>(`/v1/apps/${enc(key)}`, {
      method: "PUT",
      body: { enabled },
    })
  )
  if (result.ok) revalidatePath("/", "layout")
  return result
}

export async function createField(object: string, field: ObjectField) {
  const result = await call(() =>
    api<ObjectField>(`/v1/objects/${enc(object)}/fields`, {
      method: "POST",
      body: field,
    })
  )
  if (result.ok) revalidatePath("/", "layout")
  return result
}

export async function updateField(object: string, field: ObjectField) {
  const result = await call(() =>
    api<ObjectField>(`/v1/objects/${enc(object)}/fields/${enc(field.key)}`, {
      method: "PUT",
      body: field,
    })
  )
  if (result.ok) revalidatePath("/", "layout")
  return result
}

export async function deleteField(object: string, key: string) {
  const result = await call(() =>
    api<null>(`/v1/objects/${enc(object)}/fields/${enc(key)}`, {
      method: "DELETE",
    })
  )
  if (result.ok) revalidatePath("/", "layout")
  return result
}

export async function updateValues(
  object: string,
  id: string,
  values: Record<string, unknown>
) {
  return call(async () => {
    const out = await api<{ values: ObjectValues }>(
      `/v1/objects/${enc(object)}/records/${enc(id)}/values`,
      { method: "PATCH", body: { values } }
    )
    return out.values
  })
}

export async function orderFields(object: string, keys: string[]) {
  const result = await call(() =>
    api<{ items: ObjectField[] }>(`/v1/objects/${enc(object)}/fields/order`, {
      method: "PUT",
      body: { keys },
    })
  )
  if (result.ok) revalidatePath("/", "layout")
  return result
}
