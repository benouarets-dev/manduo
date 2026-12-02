"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  ApiError,
  type CustomerStalwartOverview,
  type Invoice,
  type RecurringInvoice,
  type RecurringInvoiceInput,
} from "@/lib/api"
import { submit } from "@/lib/submit"

function revalidateRecurring() {
  revalidatePath("/invoices")
  revalidatePath("/overview")
}

export async function getRecurringSubscriptionChoices(customerId: string) {
  try {
    const { subscriptions } = await api<CustomerStalwartOverview>(
      `/v1/customers/${encodeURIComponent(customerId)}/stalwart`
    )
    return subscriptions
      .filter(({ status }) => status === "active")
      .map(({ id, packageName, service }) => ({ id, packageName, service }))
  } catch (error) {
    if (error instanceof ApiError) return null
    throw error
  }
}

export async function createRecurringInvoice(
  input: RecurringInvoiceInput
): Promise<
  { ok: true; item: RecurringInvoice } | { ok: false; error: string }
> {
  let saved: RecurringInvoice | null = null
  const res = await submit({}, async () => {
    saved = await api<RecurringInvoice>("/v1/recurring-invoices", {
      method: "POST",
      body: input,
    })
    revalidateRecurring()
  })
  if (res.error || !saved)
    return { ok: false, error: res.error || "Fehler beim Speichern." }
  return { ok: true, item: saved }
}

export async function toggleRecurringInvoice(
  id: string,
  active: boolean
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api<RecurringInvoice>(
      `/v1/recurring-invoices/${encodeURIComponent(id)}/toggle`,
      {
        method: "POST",
        body: { active },
      }
    )
    revalidateRecurring()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function runRecurringInvoice(
  id: string
): Promise<{ ok: true; invoice: Invoice } | { ok: false; error: string }> {
  let created: Invoice | null = null
  const res = await submit({}, async () => {
    created = await api<Invoice>(
      `/v1/recurring-invoices/${encodeURIComponent(id)}/run`,
      { method: "POST" }
    )
    revalidateRecurring()
  })
  if (res.error || !created)
    return { ok: false, error: res.error || "Fehler beim Ausführen." }
  return { ok: true, invoice: created }
}

export async function deleteRecurringInvoice(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/recurring-invoices/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateRecurring()
    return true
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}
