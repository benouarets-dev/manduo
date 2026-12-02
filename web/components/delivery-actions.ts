"use server"

import { revalidatePath } from "next/cache"

import { allowed } from "@/lib/allowed"
import { api, type Delivery } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export type DeliveryKind = "invoice" | "quote" | "letter"
export type DeliveryChannel = "email" | "post" | "manual"

const paths = {
  invoice: "/v1/invoices",
  quote: "/v1/quotes",
  letter: "/v1/letters",
} as const

function addresses(raw: string) {
  return raw
    .split(/[,;\n]/)
    .map((a) => a.trim())
    .filter(Boolean)
}

/**
 * Stellt einen Entwurf aus (Rechnung) bzw. sendet ihn ab (Angebot) und versendet das Dokument
 * danach per E-Mail, per Post oder vermerkt den manuellen Versand. {nummer} in Betreff und
 * Nachricht wird durch die vergebene Nummer ersetzt.
 */
export async function deliverDocument(
  kind: DeliveryKind,
  id: string,
  draft: boolean,
  channel: DeliveryChannel,
  _: FormState,
  form: FormData
): Promise<FormState> {
  kind = allowed(kind, ["invoice", "quote", "letter"] as const)
  channel = allowed(channel, ["email", "post", "manual"] as const)
  const values = read(form, [
    "to",
    "cc",
    "subject",
    "message",
    "from",
    "recipient",
  ])
  const base = `${paths[kind]}/${encodeURIComponent(id)}`
  if (draft) {
    const issued = await submit(values, () =>
      api(`${base}/send`, { method: "POST" })
    )
    if (!issued.ok) return issued
  }
  const fill = async (text: string) => {
    if (!text.includes("{nummer}")) return text
    const doc = await api<{ number: string | null }>(base)
    return text.replaceAll("{nummer}", doc.number ?? "")
  }
  const state = await submit(values, async () =>
    api<Delivery>(`${base}/deliver`, {
      method: "POST",
      body: {
        channel,
        ...(channel === "email" && {
          to: addresses(values.to ?? ""),
          cc: addresses(values.cc ?? ""),
          subject: await fill(values.subject ?? ""),
          message: await fill(values.message ?? ""),
          from: values.from === "personal" ? "personal" : "purpose",
        }),
        ...(channel === "post" && { recipient: values.recipient ?? "" }),
      },
    })
  )
  revalidatePath(
    kind === "invoice"
      ? "/invoices"
      : kind === "quote"
        ? "/quotes"
        : "/letters",
    "layout"
  )
  // Graph-Fehler stehen im Feld „send“, das das Formular nicht zeigt.
  if (state.errors?.send) return { ...state, error: state.errors.send }
  if (!state.ok && draft) {
    return {
      ...state,
      error: `${{ invoice: "Die Rechnung wurde ausgestellt", quote: "Das Angebot wurde abgesendet", letter: "Das Schreiben wurde festgeschrieben" }[kind]}, aber der Versand ist fehlgeschlagen: ${state.error ?? ""}`,
    }
  }
  return state
}
