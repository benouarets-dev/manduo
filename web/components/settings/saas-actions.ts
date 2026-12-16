"use server"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function changeSubscriptionPlan(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["planCode", "billingCycle", "billingEmail"])
  return submit(values, () =>
    api("/v1/subscription/plan", {
      method: "PUT",
      body: {
        planCode: values.planCode,
        billingCycle: values.billingCycle,
        billingEmail: values.billingEmail,
      },
    })
  )
}

export async function cancelSubscription(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["reason"])
  return submit(values, () =>
    api("/v1/subscription/cancel", {
      method: "POST",
      body: { reason: values.reason },
    })
  )
}

export async function reactivateSubscription(): Promise<FormState> {
  return submit({}, () =>
    api("/v1/subscription/reactivate", {
      method: "POST",
    })
  )
}

export async function grantSupportAccess(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["scope", "reason", "durationHours"])
  const durationHours = Number.parseInt(values.durationHours || "24", 10)
  return submit(values, () =>
    api("/v1/support-access", {
      method: "POST",
      body: {
        scope: values.scope || "diagnostic",
        reason: values.reason,
        durationHours: Number.isFinite(durationHours) ? durationHours : 24,
      },
    })
  )
}

export async function revokeSupportAccess(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/support-access/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}

export async function operatorInspectGrant(
  grantId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["note"])
  return submit(values, () =>
    api(`/v1/operator/support-access/${encodeURIComponent(grantId)}/inspect`, {
      method: "POST",
      body: { note: values.note },
    })
  )
}

const addonCode = (form: FormData) =>
  encodeURIComponent(String(form.get("code") ?? ""))

export async function requestAddon(
  _: FormState,
  form: FormData
): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/subscription/addons/${addonCode(form)}`, { method: "POST" })
  )
}

export async function cancelAddon(
  _: FormState,
  form: FormData
): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/subscription/addons/${addonCode(form)}/cancel`, {
      method: "POST",
    })
  )
}
