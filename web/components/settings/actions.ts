"use server"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export type APIKeyItem = {
  id: string
  name: string
  prefix: string
  scopes: string[]
  createdBy: string
  createdAt: string
  lastUsedAt: string | null
  revokedAt: string | null
}

export type APIKeyList = { items: APIKeyItem[] }

export type AuditVerification = {
  valid: boolean
  count: number
  headHash: string
}

export async function createAPIKey(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["name"])
  const scopes = (
    ["read", "write", "admin", "billing:read", "mcp"] as const
  ).filter((scope) => form.get(`scope_${scope}`) === "on")
  let secret = ""
  const state = await submit(values, async () => {
    const created = await api<{ key: APIKeyItem; secret: string }>(
      "/v1/api-keys",
      {
        method: "POST",
        body: { name: values.name, scopes },
      }
    )
    secret = created.secret
    return created
  })
  return state.ok ? { ...state, secret } : state
}

export type WebhookItem = {
  id: string
  name: string
  url: string
  events: string[]
  active: boolean
  createdAt: string
}

export type WebhookList = { items: WebhookItem[] }

export async function createWebhook(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["name", "url"])
  const eventKeys = [
    "customer.created",
    "request.created",
    "ticket.created",
    "ticket.replied",
    "quote.accepted",
    "invoice.created",
    "invoice.paid",
    "project.created",
    "booking.created",
    "booking.rescheduled",
    "booking.cancelled",
    "form.submitted",
    "cms_entry.published",
  ]
  const events = eventKeys.filter((ev) => form.get(`event_${ev}`) === "on")
  let secret = ""
  const state = await submit(values, async () => {
    const created = await api<{ webhook: WebhookItem; secret: string }>(
      "/v1/webhooks",
      {
        method: "POST",
        body: { name: values.name, url: values.url, events },
      }
    )
    secret = created.secret
    return created
  })
  return state.ok ? { ...state, secret } : state
}

export async function toggleWebhook(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/webhooks/${encodeURIComponent(id)}/toggle`, { method: "POST" })
  )
}

export async function sendTestWebhook(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/webhooks/${encodeURIComponent(id)}/test`, { method: "POST" })
  )
}

export async function deleteWebhook(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/webhooks/${encodeURIComponent(id)}`, { method: "DELETE" })
  )
}

export async function revokeAPIKey(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/api-keys/${encodeURIComponent(id)}/revoke`, { method: "POST" })
  )
}

export type PaymentProviderItem = {
  provider: "stripe" | "mollie"
  accountId: string
  clearingAccount: string
  active: boolean
  updatedAt: string
}

export type PaymentProviderList = { items: PaymentProviderItem[] }

export async function configurePaymentProvider(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "provider",
    "accountId",
    "apiKey",
    "webhookSecret",
    "clearingAccount",
  ])
  let secret = ""
  const state = await submit(values, async () => {
    const res = await api<{
      provider: PaymentProviderItem
      webhookSecret: string
    }>("/v1/payment-providers", {
      method: "PUT",
      body: values,
    })
    secret = res.webhookSecret
    return res
  })
  return state.ok ? { ...state, secret } : state
}

export async function disconnectPaymentProvider(
  provider: string
): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/payment-providers/${encodeURIComponent(provider)}`, {
      method: "DELETE",
    })
  )
}
