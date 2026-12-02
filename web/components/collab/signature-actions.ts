"use server"

import { headers } from "next/headers"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { portalSlug } from "@/lib/hosts"
import { read, submit } from "@/lib/submit"

export type SignatureRequestItem = {
  id: string
  customerId: string
  scopeType: "document" | "project" | "quote"
  scopeId: string
  title: string
  description: string
  documentHash: string
  status: "pending" | "signed" | "declined"
  requestedBy: string
  signerName: string
  signerEmail: string
  signatureHash: string
  signedAt: string | null
  createdAt: string
}

async function base() {
  return portalSlug((await headers()).get("host")) ? "/v1/portal" : "/v1"
}

export async function createSignatureRequest(
  customerId: string,
  scopeType: "document" | "project" | "quote",
  scopeId: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["title", "description"])
  return submit(values, () =>
    api("/v1/signatures", {
      method: "POST",
      body: {
        customerId,
        scopeType,
        scopeId,
        title: values.title,
        description: values.description,
      },
    })
  )
}

export async function signSignatureRequest(
  id: string,
  accept: boolean,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["signerName"])
  const prefix = await base()
  return submit(values, () =>
    api(`${prefix}/signatures/${encodeURIComponent(id)}/sign`, {
      method: "POST",
      body: { signerName: values.signerName, accept },
    })
  )
}
