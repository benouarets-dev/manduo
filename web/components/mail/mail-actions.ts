"use server"

import { revalidatePath } from "next/cache"

import { api, type MailMessage } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { submit } from "@/lib/submit"

export async function getMailMessage(id: string) {
  return api<MailMessage>(`/v1/mail-messages/${encodeURIComponent(id)}`)
}

/** Ordnet eine E-Mail einem Ticket zu; ohne Ticket wird die Zuordnung gelöst. */
export async function assignMailToTicket(
  id: string,
  ticketId: string | null
): Promise<FormState> {
  const state = await submit({}, () =>
    api(`/v1/mail-messages/${encodeURIComponent(id)}/ticket`, {
      method: "PUT",
      body: { ticketId },
    })
  )
  revalidatePath("/mail-log")
  revalidatePath("/tickets", "layout")
  return state
}
