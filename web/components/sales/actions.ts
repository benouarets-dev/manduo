"use server"

import { allowed } from "@/lib/allowed"
import { revalidatePath } from "next/cache"
import { redirect } from "next/navigation"

import {
  api,
  type ApprovalRule,
  type Offer,
  type Quote,
  type QuoteInput,
  type QuoteItem,
  type Request,
} from "@/lib/api"
import type { components } from "@/lib/api-schema"
import type { FormState } from "@/lib/form"
import { divRound, parseDecimal } from "@/lib/money"
import { idempotency, read, submit } from "@/lib/submit"
import type { ItemInput } from "./items-field"

export type OrderWithdrawal = components["schemas"]["OrderWithdrawal"]
type ApprovalDelegation = components["schemas"]["ApprovalDelegation"]
export type ApprovalDelegationList =
  components["schemas"]["ApprovalDelegationList"]

const path = (id: string) => `/v1/quotes/${encodeURIComponent(id)}`
const portalPath = (id: string) => `/v1/portal/quotes/${encodeURIComponent(id)}`

export async function changeOrder(
  id: string,
  operation: "project" | "complete" | "cancel"
): Promise<FormState> {
  if (
    operation !== "project" &&
    operation !== "complete" &&
    operation !== "cancel"
  ) {
    return { error: "Unbekannte Auftragsaktion." }
  }
  return submit({}, async () => {
    const result = await api(
      `/v1/orders/${encodeURIComponent(id)}/${operation}`,
      { method: "POST" }
    )
    if (operation !== "cancel") revalidatePath("/projects")
    if (operation === "complete") revalidatePath("/projects/[id]", "page")
    return result
  })
}

function parseItems(json: string): QuoteItem[] | string {
  let rows: (ItemInput & {
    articleId?: string
    discountValue?: string
    discountMode?: "eur" | "percent"
  })[]
  try {
    rows = JSON.parse(json)
  } catch {
    return "Ungültige Positionen."
  }
  if (!Array.isArray(rows) || rows.length === 0) {
    return "Bitte mindestens einen Artikel aus dem Inventar hinzufügen."
  }
  const items: QuoteItem[] = []
  for (const [index, row] of rows.entries()) {
    const articleId = (row.articleId ?? "").trim()
    if (!articleId) {
      return `Position ${index + 1}: Es dürfen nur Artikel aus dem Inventar verwendet werden.`
    }
    const quantityMilli = parseDecimal(String(row.quantity), 3)
    const priceCents = parseDecimal(String(row.price), 2)
    if (quantityMilli === null || priceCents === null) {
      return `Position ${index + 1}: Bitte Menge und Preis mit Komma angeben, zum Beispiel 1.250,50.`
    }
    const discount = parseDecimal(row.discountValue?.trim() || "0", 2)
    if (discount === null || discount < 0) {
      return `Position ${index + 1}: Bitte einen gültigen Rabatt angeben.`
    }
    if (row.discountMode === "percent" && discount > 10000) {
      return `Position ${index + 1}: Der Rabatt darf höchstens 100 % betragen.`
    }
    if (
      row.discountMode !== "percent" &&
      discount >
        Number(divRound(BigInt(quantityMilli) * BigInt(priceCents), 1000n))
    ) {
      return `Position ${index + 1}: Der Rabatt ist höher als der Positionsbetrag.`
    }
    items.push({
      articleId,
      description: String(row.description),
      unit: String(row.unit),
      quantityMilli,
      priceCents,
      ...(discount > 0 &&
        (row.discountMode === "percent"
          ? { discountPercent: discount }
          : { discountCents: discount })),
      taxRate: row.taxRate as QuoteItem["taxRate"],
      optional: row.optional === true,
    })
  }
  return items
}

async function save(
  form: FormData,
  send: (input: QuoteInput) => Promise<Quote>
): Promise<FormState> {
  const {
    requestId,
    items: json,
    discount,
    ...values
  } = read(form, [
    "customerId",
    "requestId",
    "title",
    "intro",
    "footer",
    "date",
    "numberOverride",
    "validUntil",
    "billing",
    "items",
    "discount",
  ])
  const items = parseItems(json ?? "")
  if (typeof items === "string") {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors: { items },
      values,
    }
  }
  const discountCents = parseDecimal(discount?.trim() || "0", 2)
  if (discountCents === null) {
    return {
      error: "Bitte gib einen gültigen Angebotsrabatt ein.",
      values,
    }
  }
  const input = {
    ...values,
    requestId: requestId || null,
    items,
    discountCents,
  }
  return submit(values, () => send(input as QuoteInput))
}

export async function createQuote(_: FormState, form: FormData) {
  let id: string | undefined
  const result = await save(form, async (body) => {
    const quote = await api<Quote>("/v1/quotes", {
      method: "POST",
      body,
      headers: idempotency(form),
    })
    id = quote.id
    return quote
  })
  if (result.ok && id) redirect(`/quotes/${id}`)
  return result
}

export async function copyQuote(id: string, _: FormState, form: FormData) {
  let copyId: string | undefined
  const result = await submit({}, async () => {
    const copy = await api<Quote>(`${path(id)}/copy`, {
      method: "POST",
      headers: idempotency(form),
    })
    copyId = copy.id
  })
  if (result.ok && copyId) redirect(`/quotes/${copyId}`)
  return result
}

export async function deleteQuoteDraft(
  id: string,
  version: number,
  returnToList: boolean
) {
  const result = await submit({}, () =>
    api(path(id), {
      method: "DELETE",
      headers: { "If-Match": `"${version}"` },
    })
  )
  if (result.ok && returnToList) redirect("/quotes")
  return result
}

export async function updateQuote(
  id: string,
  version: number,
  _: FormState,
  form: FormData
) {
  return save(form, (body) =>
    api(path(id), {
      method: "PUT",
      body,
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function quoteAction(
  id: string,
  action: "send" | "revise" | "withdraw"
) {
  action = allowed(action, ["send", "revise", "withdraw"])
  return submit({}, () =>
    api<Quote>(`${path(id)}/${action}`, { method: "POST" })
  )
}

export async function recordQuoteAcceptance(
  id: string,
  revision: number,
  _: FormState,
  form: FormData
) {
  const { acceptedOn } = read(form, ["acceptedOn"])
  const selection = form.getAll("selection").map(Number)
  return submit({}, () =>
    api<Offer>(`${path(id)}/record-acceptance`, {
      method: "POST",
      body: { revision, selection, ...(acceptedOn ? { acceptedOn } : {}) },
    })
  )
}

export async function closeRequest(id: string) {
  return submit({}, () =>
    api<Request>(`/v1/requests/${encodeURIComponent(id)}/close`, {
      method: "POST",
    })
  )
}

export async function createRequest(_: FormState, form: FormData) {
  const body = read(form, ["title", "description"])
  return submit(body, () =>
    api<Request>("/v1/portal/requests", {
      method: "POST",
      body,
      headers: idempotency(form),
    })
  )
}

/** Vorgang zu genau der angezeigten Version und Auswahl. */
export async function offerAction(
  id: string,
  action: "accept" | "decline" | "approval",
  revision: number,
  selection: number[]
) {
  action = allowed(action, ["accept", "decline", "approval"])
  return submit({}, () =>
    api<Offer>(`${portalPath(id)}/${action}`, {
      method: "POST",
      body: { revision, selection },
    })
  )
}

export async function decide(
  id: string,
  revision: number,
  selection: number[],
  approve: boolean,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["comment"])
  return submit(values, () =>
    api<Offer>(`${portalPath(id)}/decision`, {
      method: "POST",
      body: { revision, selection, approve, ...values },
    })
  )
}

export async function saveRule(version: number, _: FormState, form: FormData) {
  const values = read(form, [
    "threshold",
    "secondThreshold",
    "basis",
    "windowDays",
    "budget",
    "budgetPeriod",
  ])
  const thresholdCents = parseDecimal(values.threshold ?? "", 2)
  const windowDays = parseDecimal(values.windowDays ?? "", 0)
  const rawSecond = (values.secondThreshold ?? "").trim()
  const secondThresholdCents = rawSecond ? parseDecimal(rawSecond, 2) : null
  const rawBudget = (values.budget ?? "").trim()
  const budgetCents = rawBudget ? parseDecimal(rawBudget, 2) : null
  const errors: Record<string, string> = {}
  if (thresholdCents === null) {
    errors.threshold = "Bitte mit Komma angeben, zum Beispiel 250,00."
  }
  if (windowDays === null) {
    errors.windowDays = "Bitte eine Zahl angeben."
  }
  if (rawSecond && secondThresholdCents === null) {
    errors.secondThreshold = "Bitte mit Komma angeben, zum Beispiel 1.000,00."
  }
  if (rawBudget && budgetCents === null) {
    errors.budget = "Bitte mit Komma angeben, zum Beispiel 5.000,00."
  }
  if (Object.keys(errors).length > 0) {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors,
      values,
    }
  }
  return submit(values, () =>
    api<ApprovalRule>("/v1/portal/approval-rule", {
      method: "PUT",
      body: {
        enabled: form.get("enabled") === "on",
        thresholdCents,
        secondThresholdCents,
        basis: values.basis,
        windowDays,
        allowSelf: form.get("allowSelf") === "on",
        budgetCents,
        budgetPeriod: values.budgetPeriod || "monthly",
      },
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function createDelegation(_: FormState, form: FormData) {
  const values = read(form, [
    "approverId",
    "delegateId",
    "startsOn",
    "endsOn",
    "note",
  ])
  return submit(values, () =>
    api<ApprovalDelegation>("/v1/portal/approval-delegations", {
      method: "POST",
      body: {
        ...(values.approverId ? { approverId: values.approverId } : {}),
        delegateId: values.delegateId,
        startsOn: values.startsOn,
        endsOn: values.endsOn,
        note: values.note ?? "",
      },
    })
  )
}

export async function revokeDelegation(id: string) {
  return submit({}, () =>
    api<ApprovalDelegation>(
      `/v1/portal/approval-delegations/${encodeURIComponent(id)}`,
      { method: "DELETE" }
    )
  )
}

export async function prepareWithdrawal(
  orderId: string,
  reason: string
): Promise<{ data?: OrderWithdrawal; error?: string }> {
  try {
    const data = await api<OrderWithdrawal>(
      `/v1/portal/orders/${encodeURIComponent(orderId)}/withdrawal`,
      { method: "POST", body: { reason } }
    )
    return { data }
  } catch (err) {
    return {
      error:
        err instanceof Error
          ? err.message
          : "Widerruf konnte nicht vorbereitet werden.",
    }
  }
}

export async function confirmWithdrawal(
  orderId: string,
  withdrawalId: string
): Promise<{ data?: OrderWithdrawal; error?: string }> {
  try {
    const data = await api<OrderWithdrawal>(
      `/v1/portal/orders/${encodeURIComponent(orderId)}/withdrawal/confirm`,
      { method: "POST", body: { withdrawalId } }
    )
    return { data }
  } catch (err) {
    return {
      error:
        err instanceof Error
          ? err.message
          : "Widerruf konnte nicht bestätigt werden.",
    }
  }
}
