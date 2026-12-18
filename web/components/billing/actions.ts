"use server"

import { revalidatePath } from "next/cache"
import { headers } from "next/headers"

import { api, type ExternalOffer } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { parseDecimal } from "@/lib/money"
import { portalRequestOrigin } from "@/lib/portal"
import { idempotency, read, submit } from "@/lib/submit"

const path = (id: string, action: string) =>
  `/v1/portal/external-quotes/${encodeURIComponent(id)}/${action}`

/** Vorgang zu genau dem angezeigten Stand des Angebots. */
export async function externalAction(
  id: string,
  action: "accept" | "decline" | "approval",
  revision: string
) {
  return submit({}, () =>
    api<ExternalOffer>(path(id, action), { method: "POST", body: { revision } })
  )
}

export async function externalDecide(
  id: string,
  revision: string,
  approve: boolean,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["comment"])
  return submit(values, () =>
    api<ExternalOffer>(path(id, "decision"), {
      method: "POST",
      body: { revision, approve, ...values },
    })
  )
}

type ParsedNativeInvoiceResult =
  | { error: FormState }
  | {
      values: Record<string, string>
      invoiceDiscountCents: number
      parsedItems: {
        articleId?: string
        name: string
        text: string
        unit: string
        quantityMilli: number
        priceCents: number
        discountCents?: number
        discountPercent?: number
        taxRate: number
      }[]
    }

function parseNativeInvoiceForm(form: FormData): ParsedNativeInvoiceResult {
  const values = read(form, [
    "customerId",
    "numberOverride",
    "type",
    "quoteId",
    "quoteNumber",
    "externalReference",
    "paymentTerms",
    "installmentAgreementId",
    "title",
    "date",
    "dueDate",
    "serviceDate",
    "advanceReceivedOn",
    "taxRegime",
    "draft",
    "advanceInvoiceIds",
    "constructionWork",
    "exemptionCertNumber",
    "exemptionValidUntil",
    "referenceInvoiceId",
    "invoiceDiscount",
    "items",
    "itemName",
    "itemUnit",
    "itemQuantity",
    "itemPrice",
    "itemTaxRate",
  ])

  const invoiceDiscountCents = parseDecimal(values.invoiceDiscount || "0", 2)
  if (invoiceDiscountCents === null || invoiceDiscountCents < 0) {
    return {
      error: {
        error: "Bitte gib einen gültigen Rechnungsrabatt ein.",
        values,
      } satisfies FormState,
    }
  }

  type RawItem = {
    articleId?: string
    description?: string
    quantity?: string
    unit?: string
    price?: string
    discountCents?: number
    discountPercent?: number
    taxRate?: number
  }

  let parsedItems: {
    articleId?: string
    name: string
    text: string
    unit: string
    quantityMilli: number
    priceCents: number
    discountCents?: number
    discountPercent?: number
    taxRate: number
  }[] = []

  if (values.items) {
    let raw: RawItem[]
    try {
      raw = JSON.parse(values.items) as RawItem[]
    } catch {
      return {
        error: {
          error: "Bitte prüfe die Positionen.",
          errors: { items: "Ungültige Positionsdaten." },
          values,
        } satisfies FormState,
      }
    }
    if (!Array.isArray(raw) || raw.length === 0) {
      return {
        error: {
          error: "Bitte füge mindestens eine Position hinzu.",
          errors: { items: "Mindestens eine Position erforderlich." },
          values,
        } satisfies FormState,
      }
    }
    for (let i = 0; i < raw.length; i++) {
      const it = raw[i]
      const articleId = (it.articleId ?? "").trim()
      const desc = (it.description ?? "").trim()
      const qty = parseDecimal(it.quantity || "1", 3)
      const price = parseDecimal(it.price || "", 2)
      if (!desc) {
        return {
          error: {
            error: "Bitte prüfe die markierten Felder.",
            errors: { items: `Position ${i + 1}: Beschreibung erforderlich.` },
            values,
          },
        }
      }
      if (qty === null || qty <= 0) {
        return {
          error: {
            error: "Bitte prüfe die markierten Felder.",
            errors: {
              items: `Position ${i + 1}: Bitte eine positive Menge angeben.`,
            },
            values,
          },
        }
      }
      if (price === null || price < 0) {
        return {
          error: {
            error: "Bitte prüfe die markierten Felder.",
            errors: {
              items: `Position ${i + 1}: Bitte einen gültigen Netto-Einzelpreis angeben.`,
            },
            values,
          },
        }
      }
      const [firstLine, ...restLines] = desc.split("\n")
      const discountCents = Math.max(
        0,
        Math.round(Number(it.discountCents ?? 0))
      )
      const discountPercent = Math.max(
        0,
        Math.round(Number(it.discountPercent ?? 0))
      )
      parsedItems.push({
        ...(articleId ? { articleId } : {}),
        name: firstLine.trim().slice(0, 200),
        text: restLines.join("\n").trim(),
        unit: (it.unit ?? "").trim() || "Stk",
        quantityMilli: qty,
        priceCents: price,
        ...(discountCents > 0 ? { discountCents } : {}),
        ...(discountPercent > 0 ? { discountPercent } : {}),
        taxRate: Number(it.taxRate ?? 1900),
      })
    }
  } else {
    const qty = parseDecimal(values.itemQuantity || "1", 3)
    const price = parseDecimal(values.itemPrice || "0", 2)
    if (qty === null || qty <= 0) {
      return {
        error: {
          error: "Bitte prüfe die markierten Felder.",
          errors: { itemQuantity: "Bitte eine positive Menge angeben." },
          values,
        } satisfies FormState,
      }
    }
    if (price === null || price < 0) {
      return {
        error: {
          error: "Bitte prüfe die markierten Felder.",
          errors: {
            itemPrice: "Bitte einen gültigen Netto-Einzelpreis angeben.",
          },
          values,
        } satisfies FormState,
      }
    }
    parsedItems = [
      {
        name: values.itemName,
        text: "",
        unit: values.itemUnit || "Stk",
        quantityMilli: qty,
        priceCents: price,
        taxRate: Number(values.itemTaxRate ?? 1900),
      },
    ]
  }
  return { values, parsedItems, invoiceDiscountCents }
}

export async function createNativeInvoice(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const parsed = parseNativeInvoiceForm(form)
  if ("error" in parsed) return parsed.error
  const { values, parsedItems, invoiceDiscountCents } = parsed
  const invType = values.type || "invoice"
  return submit(values, async () => {
    if (invType === "final") {
      let advanceInvoiceIds: string[] = []
      if (values.advanceInvoiceIds) {
        try {
          const decoded = JSON.parse(values.advanceInvoiceIds)
          if (Array.isArray(decoded)) {
            advanceInvoiceIds = decoded.filter(
              (id): id is string => typeof id === "string" && id.length > 0
            )
          }
        } catch {
          advanceInvoiceIds = []
        }
      }
      const res = await api("/v1/invoices/final", {
        method: "POST",
        body: {
          customerId: values.customerId,
          quoteId: values.quoteId || null,
          quoteNumber: values.quoteNumber || "",
          externalReference: values.externalReference || "",
          paymentTerms: values.paymentTerms || "",
          title: values.title,
          date: values.date || undefined,
          dueDate: values.dueDate || null,
          serviceDate: values.serviceDate || null,
          taxRegime: values.taxRegime || undefined,
          advanceInvoiceIds,
          constructionWork: values.constructionWork === "true",
          exemptionCertNumber: values.exemptionCertNumber || "",
          exemptionValidUntil: values.exemptionValidUntil || null,
          invoiceDiscountCents,
          numberOverride: values.numberOverride,
          items: parsedItems,
        },
      })
      revalidatePath("/invoices")
      return res
    }
    if (invType === "credit_note") {
      const res = await api("/v1/credit-notes", {
        method: "POST",
        body: {
          customerId: values.customerId,
          invoiceId: values.referenceInvoiceId || null,
          quoteId: values.quoteId || null,
          quoteNumber: values.quoteNumber || "",
          externalReference: values.externalReference || "",
          title: values.title,
          date: values.date || undefined,
          serviceDate: values.serviceDate || null,
          taxRegime: values.taxRegime || undefined,
          invoiceDiscountCents,
          numberOverride: values.numberOverride,
          items: parsedItems,
        },
      })
      revalidatePath("/invoices")
      return res
    }
    const res = await api("/v1/invoices", {
      method: "POST",
      body: {
        customerId: values.customerId,
        type: invType,
        quoteId: values.quoteId || null,
        quoteNumber: values.quoteNumber || "",
        externalReference: values.externalReference || "",
        paymentTerms: values.paymentTerms || "",
        installmentAgreementId:
          invType === "installment"
            ? values.installmentAgreementId || null
            : null,
        title: values.title,
        date: values.date || undefined,
        dueDate: values.dueDate || null,
        serviceDate: values.serviceDate || null,
        advanceReceivedOn:
          invType === "advance" ? values.advanceReceivedOn || null : null,
        taxRegime: values.taxRegime || undefined,
        draft: values.draft === "true",
        invoiceDiscountCents,
        numberOverride: values.numberOverride,
        items: parsedItems,
      },
    })
    revalidatePath("/invoices")
    return res
  })
}

export async function updateNativeInvoice(
  id: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const parsed = parseNativeInvoiceForm(form)
  if ("error" in parsed) return parsed.error
  const { values, parsedItems, invoiceDiscountCents } = parsed
  const invType = values.type || "invoice"
  return submit(values, async () => {
    const res = await api(`/v1/invoices/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: {
        customerId: values.customerId,
        type: invType,
        quoteId: values.quoteId || null,
        quoteNumber: values.quoteNumber || "",
        externalReference: values.externalReference || "",
        paymentTerms: values.paymentTerms || "",
        installmentAgreementId:
          invType === "installment"
            ? values.installmentAgreementId ||
              "00000000-0000-0000-0000-000000000000"
            : null,
        title: values.title,
        date: values.date || undefined,
        dueDate: values.dueDate || null,
        serviceDate: values.serviceDate || null,
        advanceReceivedOn:
          invType === "advance" ? values.advanceReceivedOn || null : null,
        taxRegime: values.taxRegime || undefined,
        invoiceDiscountCents,
        numberOverride: values.numberOverride,
        items: parsedItems,
      },
    })
    revalidatePath("/invoices")
    return res
  })
}

export async function sendNativeInvoice(id: string) {
  return submit({}, async () => {
    const res = await api(`/v1/invoices/${encodeURIComponent(id)}/send`, {
      method: "POST",
    })
    revalidatePath("/invoices")
    return res
  })
}

export async function issueInstallment(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, [
    "date",
    "dueDate",
    "taxRegime",
    "taxRate",
    "advanceReceivedOn",
  ])
  return submit(values, () =>
    api(`/v1/invoice-installment-drafts/${encodeURIComponent(id)}/issue`, {
      method: "POST",
      headers: idempotency(form),
      body: {
        date: values.date || undefined,
        dueDate: values.dueDate || null,
        taxRegime: values.taxRegime,
        taxRate: values.taxRate ? Number(values.taxRate) : undefined,
        advanceReceivedOn: values.advanceReceivedOn || null,
      },
    })
  )
}

export async function matchInstallment(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["number"])
  return submit(values, () =>
    api(`/v1/invoice-installment-drafts/${encodeURIComponent(id)}/match`, {
      method: "POST",
      headers: idempotency(form),
      body: values,
    })
  )
}

export async function recordInvoicePayment(
  invoiceId: string,
  amountCents: number,
  _?: FormState,
  form?: FormData
) {
  // Tag des Zahlungseingangs (Zuflussprinzip der EÜR); leer heißt heute.
  const paidOn = String(form?.get("paidOn") ?? "").trim()
  return submit({ paidOn }, () =>
    api(`/v1/invoices/${encodeURIComponent(invoiceId)}/payment`, {
      method: "POST",
      body: { amountCents, ...(paidOn && { paidOn }) },
    })
  )
}

export async function setInvoicePaymentDate(
  invoiceId: string,
  paymentId: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["paidOn"])
  return submit(values, () =>
    api(
      `/v1/invoices/${encodeURIComponent(invoiceId)}/payments/${encodeURIComponent(paymentId)}`,
      { method: "PATCH", body: { paidOn: values.paidOn } }
    )
  )
}

export async function cancelNativeInvoice(invoiceId: string) {
  return submit({}, () =>
    api(`/v1/invoices/${encodeURIComponent(invoiceId)}/cancel`, {
      method: "POST",
    })
  )
}

export async function createInvoiceReminder(
  invoiceId: string,
  expectedLevel: number,
  _: FormState,
  form: FormData
) {
  return submit({}, () =>
    api(`/v1/invoices/${encodeURIComponent(invoiceId)}/reminders`, {
      method: "POST",
      body: {
        expectedLevel,
        includeDefaultCharge: form.get("includeDefaultCharge") === "true",
      },
    })
  )
}

export async function startPortalCheckout(invoiceId: string) {
  let checkoutUrl = ""
  const state = await submit({}, async () => {
    const res = await api<{ checkoutUrl: string }>(
      `/v1/portal/invoices/${encodeURIComponent(invoiceId)}/checkout`,
      {
        method: "POST",
        body: {
          returnOrigin:
            portalRequestOrigin((await headers()).get("host")) ?? "",
        },
      }
    )
    checkoutUrl = res.checkoutUrl
    return res
  })
  return { ...state, checkoutUrl }
}

export async function retryPortalCardPayment(invoiceId: string) {
  return submit({}, () =>
    api(
      `/v1/portal/invoices/${encodeURIComponent(invoiceId)}/retry-card-payment`,
      {
        method: "POST",
      }
    )
  )
}
