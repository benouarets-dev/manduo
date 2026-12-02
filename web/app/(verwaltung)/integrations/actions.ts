"use server"

import { api, type Integration } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

const path = "/v1/integrations/sevdesk"

export type SevdeskCutoverStatus = {
  currentMaster: "manduo" | "sevdesk"
  invoicePrefix: string
  ready: boolean
  blockers: {
    pendingInvoiceDrafts: number
    openInstallmentDrafts: number
    pendingSevdeskCommands: number
    pendingExternalDecisions: number
    unsyncedOnlinePayments: number
  }
  openOriginInvoices: number
  history: {
    id: string
    fromMaster: string
    toMaster: string
    cutoverDate: string
    numberPrefix: string
    executedAt: string
  }[]
}

export async function connect(_: FormState, form: FormData) {
  const body = read(form, ["token", "confirm"])
  // Der Token wird nie an den Browser zurückgegeben.
  return submit({}, () => api<Integration>(path, { method: "PUT", body }), {
    confirm: body.confirm ?? "",
  })
}

export async function disconnect() {
  return submit({}, () => api<Integration>(path, { method: "DELETE" }))
}

export async function syncNow() {
  return submit({}, () => api<Integration>(`${path}/sync`, { method: "POST" }))
}

export async function migrateSevdeskToManduo(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["token", "cutoverDate", "numberPrefix"])
  return submit(
    {
      cutoverDate: values.cutoverDate ?? "",
      numberPrefix: values.numberPrefix ?? "",
    },
    () =>
      api(`${path}/migrate`, {
        method: "POST",
        body: {
          token: values.token,
          cutoverDate: values.cutoverDate,
          numberPrefix: values.numberPrefix,
        },
      })
  )
}
