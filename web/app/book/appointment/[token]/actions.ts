"use server"

import { publicApi } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function cancelGuestBooking(
  token: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["reason"])
  return submit(values, () =>
    publicApi(
      `/v1/public/booking/manage/${encodeURIComponent(token)}/cancel`,
      { method: "POST", body: { reason: values.reason } }
    )
  )
}

export async function rescheduleGuestBooking(
  token: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["startsAt"])
  return submit(values, () =>
    publicApi(
      `/v1/public/booking/manage/${encodeURIComponent(token)}/reschedule`,
      { method: "POST", body: { startsAt: values.startsAt } }
    )
  )
}
