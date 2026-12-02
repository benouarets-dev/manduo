"use server"

import { headers } from "next/headers"

import {
  api,
  type Contact,
  type ContactInput,
  type Invitation,
  type Me,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { portalSlug, portalUrl } from "@/lib/hosts"
import { idempotency, read, submit } from "@/lib/submit"

/** Ohne Kunde handelt ein Admin im Portal für den eigenen Kunden. */
function path(customer: string | null, contact?: string, action?: string) {
  const base = customer
    ? `/v1/customers/${encodeURIComponent(customer)}/contacts`
    : "/v1/portal/contacts"
  return [base, contact && encodeURIComponent(contact), action]
    .filter(Boolean)
    .join("/")
}

const fields = ["firstName", "lastName", "email", "phone", "role"]

const body = (values: Record<string, string>, form: FormData) =>
  ({ ...values, approver: form.get("approver") === "true" }) as ContactInput

export async function createContact(
  customer: string | null,
  _: FormState,
  form: FormData
) {
  const values = read(form, fields)
  return submit(values, () =>
    api<Contact>(path(customer), {
      method: "POST",
      body: body(values, form),
      headers: idempotency(form),
    })
  )
}

export async function updateContact(
  customer: string | null,
  id: string,
  version: number,
  _: FormState,
  form: FormData
) {
  const values = read(form, fields)
  return submit(values, () =>
    api<Contact>(path(customer, id), {
      method: "PUT",
      body: body(values, form),
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function setEnabled(
  customer: string | null,
  id: string,
  enabled: boolean
) {
  return submit({}, () =>
    api<Contact>(path(customer, id, enabled ? "enable" : "disable"), {
      method: "POST",
    })
  )
}

export async function inviteContact(customer: string | null, id: string) {
  return submit({}, async () => {
    const host = (await headers()).get("host")
    const slug = portalSlug(host) || (await api<Me>("/v1/me")).tenantSlug
    const { token } = await api<Invitation>(path(customer, id, "invitation"), {
      method: "POST",
    })
    // Im Fragment gelangt das Token nicht in Server-Logs.
    return { secret: `${portalUrl(slug, host)}/invitation#${token}` }
  })
}
