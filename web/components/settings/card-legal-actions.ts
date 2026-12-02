"use server"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function saveCardLegal(
  field: "terms" | "privacyNotice",
  _: FormState,
  form: FormData
) {
  const body = read(form, [field])
  return submit(body, () =>
    api("/v1/payment-card/legal", { method: "PATCH", body })
  )
}
