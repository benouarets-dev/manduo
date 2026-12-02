"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  type CustomerCRMDetails,
  type CustomerCRMUpdateInput,
  type CustomerNote,
  type CustomerPrice,
  type CustomerPriceInput,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { submit } from "@/lib/submit"

function revalidateCustomer(id: string) {
  revalidatePath(`/customers/${id}`)
  revalidatePath("/customers")
  revalidatePath("/settings")
}

export async function saveCustomerCRM(
  id: string,
  input: CustomerCRMUpdateInput
): Promise<
  { ok: true; details: CustomerCRMDetails } | { ok: false; error: string }
> {
  let saved: CustomerCRMDetails | null = null
  const res = await submit({}, async () => {
    saved = await api<CustomerCRMDetails>(
      `/v1/customers/${encodeURIComponent(id)}/crm`,
      {
        method: "PUT",
        body: input,
      }
    )
    revalidateCustomer(id)
  })
  if (res.error || !saved) {
    return { ok: false, error: res.error || "Speichern fehlgeschlagen." }
  }
  return { ok: true, details: saved }
}

export async function addCustomerNote(
  id: string,
  body: string
): Promise<{ ok: true; note: CustomerNote } | { ok: false; error: string }> {
  let saved: CustomerNote | null = null
  const res = await submit({}, async () => {
    saved = await api<CustomerNote>(
      `/v1/customers/${encodeURIComponent(id)}/notes`,
      {
        method: "POST",
        body: { body },
      }
    )
    revalidateCustomer(id)
  })
  if (res.error || !saved) {
    return {
      ok: false,
      error: res.error || "Notiz konnte nicht gespeichert werden.",
    }
  }
  return { ok: true, note: saved }
}

export async function deleteCustomerNote(
  id: string,
  noteId: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(
      `/v1/customers/${encodeURIComponent(id)}/notes/${encodeURIComponent(noteId)}`,
      { method: "DELETE" }
    )
    revalidateCustomer(id)
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function upsertCustomerPrice(
  id: string,
  input: CustomerPriceInput
): Promise<{ ok: true; price: CustomerPrice } | { ok: false; error: string }> {
  let saved: CustomerPrice | null = null
  const res = await submit({}, async () => {
    saved = await api<CustomerPrice>(
      `/v1/customers/${encodeURIComponent(id)}/prices`,
      {
        method: "POST",
        body: input,
      }
    )
    revalidateCustomer(id)
  })
  if (res.error || !saved) {
    return {
      ok: false,
      error: res.error || "Kundenpreis konnte nicht gespeichert werden.",
    }
  }
  return { ok: true, price: saved }
}

export async function deleteCustomerPrice(
  id: string,
  priceId: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(
      `/v1/customers/${encodeURIComponent(id)}/prices/${encodeURIComponent(priceId)}`,
      { method: "DELETE" }
    )
    revalidateCustomer(id)
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function setCustomerPaymentMethod(
  id: string,
  _: FormState,
  form: FormData
) {
  const value = form.get("paymentMethodId")
  if (typeof value !== "string") {
    return {
      error: "Bitte wähle eine Zahlungsmethode oder „Keine hinterlegt“.",
    }
  }
  return submit({ paymentMethodId: value }, async () => {
    await api(`/v1/customers/${encodeURIComponent(id)}/payment-method`, {
      method: "PUT",
      body: { paymentMethodId: value || null },
    })
    revalidatePath(`/customers/${id}`)
  })
}

export async function setCustomerSubscriptionPayment(
  id: string,
  _: FormState,
  form: FormData
) {
  return submit({}, async () => {
    await api(`/v1/customers/${encodeURIComponent(id)}/subscription-payment`, {
      method: "PUT",
      body: { allowSepa: form.get("allowSepa") === "on" },
    })
    revalidatePath(`/customers/${id}`)
  })
}
