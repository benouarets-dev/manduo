"use server"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function processGDPRRequest(
  id: string,
  action: "execute" | "reject",
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["resolutionNote"])
  return submit(values, () =>
    api(`/v1/gdpr/requests/${encodeURIComponent(id)}/process`, {
      method: "POST",
      body: { action, resolutionNote: values.resolutionNote },
    })
  )
}

export async function executeCustomerGDPRErasure(
  customerId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["reason", "resolutionNote"])
  return submit(values, () =>
    api(`/v1/customers/${encodeURIComponent(customerId)}/gdpr-erasure`, {
      method: "POST",
      body: {
        reason: values.reason,
        resolutionNote: values.resolutionNote,
      },
    })
  )
}

export async function requestPortalGDPRErasure(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["reason"])
  return submit(values, () =>
    api("/v1/portal/privacy/erasure-request", {
      method: "POST",
      body: { reason: values.reason },
    })
  )
}
