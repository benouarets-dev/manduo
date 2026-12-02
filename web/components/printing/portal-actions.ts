"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  upload,
  type PrintJob,
  type PrintQuote,
  type PrintQuoteInput,
} from "@/lib/api"
import { submit } from "@/lib/submit"

async function run<T>(send: () => Promise<T>, revalidate = true) {
  let data: T | undefined
  const res = await submit({}, async () => {
    data = await send()
    if (revalidate) {
      revalidatePath("/print")
      revalidatePath("/marketplace")
    }
    return data
  })
  if (res.error || res.errors) {
    return {
      ok: false as const,
      error:
        Object.values(res.errors ?? {})[0] ||
        res.error ||
        "Das hat nicht geklappt.",
    }
  }
  return { ok: true as const, data: data as T }
}

export async function quotePortalPrint(input: PrintQuoteInput) {
  return run(
    () =>
      api<PrintQuote>("/v1/portal/print/quote", {
        method: "POST",
        body: input,
      }),
    false
  )
}

/** Brief aufgeben: PDF hochladen, Preis wird vom Druckguthaben abgebucht. */
export async function createPrintJob(form: FormData) {
  const file = form.get("file")
  if (!(file instanceof File) || file.size === 0) {
    return { ok: false as const, error: "Bitte ein PDF auswählen." }
  }
  const expected = Number(form.get("expectedTotalCents"))
  return run(() =>
    upload<PrintJob>(
      "/v1/portal/print/jobs",
      {
        title: String(form.get("title") ?? ""),
        recipient: String(form.get("recipient") ?? ""),
        duplex: form.get("duplex") === "true",
        color: form.get("color") === "true",
        service: String(form.get("service") ?? ""),
        expectedTotalCents: Number.isFinite(expected) ? expected : null,
      },
      file
    )
  )
}

/** Stornieren, solange der Brief noch nicht gedruckt wird; das Guthaben wird erstattet. */
export async function cancelPortalPrintJob(id: string) {
  return run(() =>
    api<PrintJob>(`/v1/portal/print/jobs/${encodeURIComponent(id)}/cancel`, {
      method: "POST",
    })
  )
}

/** Druckauftrag über der Betragsgrenze freigeben oder (mit Grund) ablehnen. */
export async function decidePrintJob(
  id: string,
  approve: boolean,
  comment = ""
) {
  return run(() =>
    api<PrintJob>(`/v1/portal/print/jobs/${encodeURIComponent(id)}/decision`, {
      method: "POST",
      body: { approve, comment },
    })
  )
}
