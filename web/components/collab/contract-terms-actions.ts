"use server"

import { revalidatePath } from "next/cache"

import { api, type ContractTerms, type ContractTermsInput } from "@/lib/api"
import { submit } from "@/lib/submit"

function path(id: string) {
  return `/v1/documents/${encodeURIComponent(id)}/terms`
}

function refresh(id: string) {
  revalidatePath(`/documents/${id}`)
  revalidatePath("/documents")
}

export async function saveContractTerms(id: string, input: ContractTermsInput) {
  const res = await submit({}, () =>
    api<ContractTerms>(path(id), { method: "PUT", body: input })
  )
  if (res.ok) refresh(id)
  return res
}

export async function deleteContractTerms(id: string) {
  const res = await submit({}, () => api(path(id), { method: "DELETE" }))
  if (res.ok) refresh(id)
  return res
}

export async function setContractCancelled(id: string, cancelled: boolean) {
  const res = await submit({}, () =>
    api(`${path(id)}/${cancelled ? "cancel" : "reinstate"}`, { method: "POST" })
  )
  if (res.ok) refresh(id)
  return res
}
