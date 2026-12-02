"use server"

import { revalidatePath } from "next/cache"

import { api, type BusinessLetter, type CreateLettersResult } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function createBusinessLetters(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "kind",
    "batchTitle",
    "customerId",
    "customerIdsJson",
    "recipientContact",
    "subject",
    "salutation",
    "body",
    "closing",
    "senderName",
    "letterDate",
    "ourRef",
    "visibility",
  ])
  const allActiveCustomers = form.get("allActiveCustomers") === "on"
  let customerIds: string[] = []
  try {
    const parsed = JSON.parse(values.customerIdsJson || "[]")
    if (Array.isArray(parsed)) {
      customerIds = parsed.map(String).filter(Boolean)
    }
  } catch {
    customerIds = []
  }
  return submit(values, async () => {
    const res = await api<CreateLettersResult>("/v1/letters", {
      method: "POST",
      body: {
        kind: values.kind || "single",
        batchTitle: values.batchTitle,
        customerId: values.customerId || undefined,
        customerIds,
        allActiveCustomers,
        recipientContact: values.recipientContact,
        subject: values.subject,
        salutation: values.salutation,
        body: values.body,
        closing: values.closing,
        senderName: values.senderName,
        letterDate: values.letterDate,
        ourRef: values.ourRef,
        visibility: values.visibility || "internal",
      },
    })
    revalidatePath("/letters")
    return res
  })
}

export async function updateBusinessLetter(
  id: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "customerId",
    "recipientContact",
    "subject",
    "salutation",
    "body",
    "closing",
    "senderName",
    "letterDate",
    "ourRef",
    "visibility",
  ])
  return submit(values, async () => {
    const res = await api<BusinessLetter>(
      `/v1/letters/${encodeURIComponent(id)}`,
      {
        method: "PUT",
        body: {
          customerId: values.customerId || undefined,
          recipientContact: values.recipientContact,
          subject: values.subject,
          salutation: values.salutation,
          body: values.body,
          closing: values.closing,
          senderName: values.senderName,
          letterDate: values.letterDate,
          ourRef: values.ourRef,
          visibility: values.visibility || "internal",
        },
      }
    )
    revalidatePath("/letters")
    return res
  })
}

export async function deleteBusinessLetter(id: string): Promise<FormState> {
  return submit({}, async () => {
    await api(`/v1/letters/${encodeURIComponent(id)}`, { method: "DELETE" })
    revalidatePath("/letters")
  })
}
