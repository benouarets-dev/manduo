"use server"

import { api, type PortalLegalText } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function savePortalLegalText(
  kind: PortalLegalText["kind"],
  _: FormState,
  form: FormData
) {
  const fields = read(form, ["source", "content", "url", "showOnBooking"])
  const body = {
    ...(kind !== "imprint" && fields.source === "link"
      ? { url: fields.url }
      : { content: fields.content }),
    showOnBooking: fields.showOnBooking === "true",
  }
  return submit(fields, () =>
    api(`/v1/portal-legal-texts/${encodeURIComponent(kind)}`, {
      method: "PUT",
      body,
    })
  )
}
