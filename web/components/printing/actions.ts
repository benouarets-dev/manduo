"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  type PostageRate,
  type PrintCreditPack,
  type PrintCreditPackInput,
  type PrintJob,
  type PrintGatewayDashboardKey,
  type PrintGatewayDashboardKeyCreated,
  type PrintGatewayPairing,
  type PrintQuote,
  type PrintQuoteInput,
  type PrintSettings,
  type PrintSettingsInput,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { parseDecimal } from "@/lib/money"
import { read, submit } from "@/lib/submit"

type Result<T> =
  | { ok: true; data: T }
  | { ok: false; error: string; errors?: Record<string, string> }

/** Führt einen API-Aufruf aus und liefert Daten oder die Fehlermeldung für die Oberfläche. */
async function run<T>(
  send: () => Promise<T>,
  revalidate = true
): Promise<Result<T>> {
  let data: T | undefined
  const res = await submit({}, async () => {
    data = await send()
    if (revalidate) {
      revalidatePath("/print")
      revalidatePath("/packages")
    }
    return data
  })
  if (res.error || res.errors) {
    return {
      ok: false,
      error:
        res.error ||
        Object.values(res.errors ?? {})[0] ||
        "Speichern fehlgeschlagen.",
      errors: res.errors,
    }
  }
  return { ok: true, data: data as T }
}

export async function savePrintSettings(input: PrintSettingsInput) {
  return run(() =>
    api<PrintSettings>("/v1/print/settings", { method: "PUT", body: input })
  )
}

export async function savePostageRates(items: PostageRate[]) {
  return run(() =>
    api<{ items: PostageRate[] }>("/v1/print/postage-rates", {
      method: "PUT",
      body: { items },
    })
  )
}

export async function saveCreditPack(
  id: string | null,
  input: PrintCreditPackInput
) {
  return run(() =>
    api<PrintCreditPack>(
      id
        ? `/v1/print/credit-packs/${encodeURIComponent(id)}`
        : "/v1/print/credit-packs",
      { method: id ? "PUT" : "POST", body: input }
    )
  )
}

export async function quotePrint(input: PrintQuoteInput) {
  return run(
    () => api<PrintQuote>("/v1/print/quote", { method: "POST", body: input }),
    false
  )
}

/** Guthabenpaket aus dem gemeinsamen Paketdialog (Dienst „Druckservice“) speichern. */
export async function saveCreditPackForm(
  packId: string | null,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["name", "articleId", "credit"])
  const creditCents = parseDecimal(values.credit || "", 2)
  if (!creditCents || creditCents <= 0) {
    return { values, errors: { credit: "Bitte ein Guthaben angeben." } }
  }
  if (!values.articleId) {
    return { values, errors: { articleId: "Bitte einen Artikel wählen." } }
  }
  return submit(values, async () => {
    const res = await api<PrintCreditPack>(
      packId
        ? `/v1/print/credit-packs/${encodeURIComponent(packId)}`
        : "/v1/print/credit-packs",
      {
        method: packId ? "PUT" : "POST",
        body: {
          name: values.name?.trim() ?? "",
          articleId: values.articleId,
          creditCents,
          active: form.get("active") === "on" || form.get("active") === "true",
        },
      }
    )
    revalidatePath("/packages")
    return res
  })
}

/** Auftrag weiterführen (Druck starten, gedruckt, aufgegeben, fehlgeschlagen mit Grund). */
export async function setPrintJobStatus(
  id: string,
  status: "queued" | "printing" | "printed" | "posted" | "failed",
  note = ""
) {
  return run(() =>
    api<PrintJob>(`/v1/print/jobs/${encodeURIComponent(id)}/status`, {
      method: "POST",
      body: { status, note },
    })
  )
}

/** Stornieren und erstatten, solange der Auftrag noch nicht gedruckt wird. */
export async function cancelPrintJob(id: string) {
  return run(() =>
    api<PrintJob>(`/v1/print/jobs/${encodeURIComponent(id)}/cancel`, {
      method: "POST",
    })
  )
}

/** Mehrere Aufträge gemeinsam weiterführen (alles oder nichts). */
export async function setPrintJobsStatus(
  ids: string[],
  status: "printing" | "printed" | "posted"
) {
  return run(() =>
    api<{ items: PrintJob[] }>("/v1/print/jobs/batch-status", {
      method: "POST",
      body: { ids, status },
    })
  )
}

/** Gateway anlegen; der Kopplungscode wird nur jetzt angezeigt. */
export async function createPrintGateway(name: string) {
  return run(() =>
    api<PrintGatewayPairing>("/v1/print/gateways", {
      method: "POST",
      body: { name },
    })
  )
}

export async function newPrintGatewayCode(id: string) {
  return run(() =>
    api<PrintGatewayPairing>(
      `/v1/print/gateways/${encodeURIComponent(id)}/pairing-code`,
      { method: "POST" }
    )
  )
}

export async function revokePrintGateway(id: string) {
  return run(() =>
    api(`/v1/print/gateways/${encodeURIComponent(id)}/revoke`, {
      method: "POST",
    })
  )
}

export async function setDefaultPrinter(gatewayId: string, printerId: string) {
  return run(() =>
    api("/v1/print/printers/default", {
      method: "PUT",
      body: { gatewayId, printerId },
    })
  )
}

/** Dashboard-Zugänge (TOTP) eines Gateways, ohne Geheimnis. */
export async function listDashboardKeys(gatewayId: string) {
  return run(
    () =>
      api<{ items: PrintGatewayDashboardKey[] }>(
        `/v1/print/gateways/${encodeURIComponent(gatewayId)}/dashboard-keys`
      ),
    false
  )
}

/** Zugang erzeugen; Geheimnis und otpauth-Adresse gibt es nur in dieser Antwort. */
export async function createDashboardKey(gatewayId: string, label: string) {
  return run(
    () =>
      api<PrintGatewayDashboardKeyCreated>(
        `/v1/print/gateways/${encodeURIComponent(gatewayId)}/dashboard-keys`,
        { method: "POST", body: { label } }
      ),
    false
  )
}

/** Zugang entziehen; das Gateway beendet offene Sitzungen damit sofort. */
export async function deleteDashboardKey(gatewayId: string, keyId: string) {
  return run(
    () =>
      api(
        `/v1/print/gateways/${encodeURIComponent(gatewayId)}/dashboard-keys/${encodeURIComponent(keyId)}`,
        { method: "DELETE" }
      ),
    false
  )
}
