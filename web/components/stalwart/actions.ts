"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  type MailRules,
  type CustomerStalwartOverview,
  type CustomerStalwartSubscription,
  type CustomerStalwartSubscriptionInput,
  type StalwartConfig,
  type StalwartConfigInput,
  type StalwartDirectoryOverview,
  type StalwartDomain,
  type StalwartDomainInput,
  type StalwartMailbox,
  type StalwartMailboxInput,
  type StalwartMailboxPackageInput,
  type StalwartPackageInput,
  type StalwartTenantInput,
  type StalwartTestResult,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

function revalidateStalwart(customerId?: string) {
  revalidatePath("/integrations")
  revalidatePath("/mail/mailboxes")
  revalidatePath("/mail/domains")
  revalidatePath("/packages")
  if (customerId) {
    revalidatePath(`/customers/${customerId}`)
  }
}

export async function saveStalwartConfig(
  input: StalwartConfigInput
): Promise<
  { ok: true; config: StalwartConfig } | { ok: false; error: string }
> {
  let saved: StalwartConfig | null = null
  const res = await submit({}, async () => {
    saved = await api<StalwartConfig>("/v1/integrations/stalwart", {
      method: "PUT",
      body: input,
    })
    revalidateStalwart()
  })
  if (res.error || !saved)
    return { ok: false, error: res.error || "Speichern fehlgeschlagen." }
  return { ok: true, config: saved }
}

export async function testStalwartConnection(): Promise<
  { ok: true; result: StalwartTestResult } | { ok: false; error: string }
> {
  let result: StalwartTestResult | null = null
  const res = await submit({}, async () => {
    result = await api<StalwartTestResult>("/v1/integrations/stalwart/test", {
      method: "POST",
    })
    revalidateStalwart()
  })
  if (res.error || !result)
    return { ok: false, error: res.error || "Verbindungstest fehlgeschlagen." }
  return { ok: true, result }
}

export async function disconnectStalwart(): Promise<
  { ok: true } | { ok: false; error: string }
> {
  const res = await submit({}, async () => {
    await api("/v1/integrations/stalwart", { method: "DELETE" })
    revalidateStalwart()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function saveStalwartPackage(
  packageId: string | null,
  _: FormState,
  form: FormData
) {
  const values = read(form, [
    "name",
    "service",
    "monthlyArticleId",
    "yearlyArticleId",
    "oneTimeArticleId",
    "kind",
    "mailboxCount",
    "quotaGb",
    "billingCycle",
    "description",
  ])
  const quotaMb = Math.round(
    Number(values.quotaGb?.trim().replace(",", ".") ?? "") * 1024
  )
  if (!Number.isSafeInteger(quotaMb) || quotaMb < 0) {
    return {
      error: "Bitte prüfe das Speicherkontingent.",
      errors: { quotaGb: "Gib einen nicht negativen Speicherwert in GB ein." },
      values,
    }
  }
  const mailboxCount =
    values.kind === "storage_addon" ? 0 : Number(values.mailboxCount || "1")
  if (
    !Number.isInteger(mailboxCount) ||
    mailboxCount < 0 ||
    mailboxCount > 2147483647
  ) {
    return {
      error: "Bitte prüfe die Anzahl der Postfächer.",
      errors: {
        mailboxCount: "Gib eine ganze Anzahl zwischen 0 und 2.147.483.647 ein.",
      },
      values,
    }
  }
  const payload: StalwartPackageInput = {
    name: values.name?.trim() ?? "",
    service: values.service?.trim(),
    tariffArticleIds: {
      monthly: values.monthlyArticleId || null,
      yearly: values.yearlyArticleId || null,
      one_time: values.oneTimeArticleId || null,
    },
    kind: (values.kind || "mailbox") as StalwartPackageInput["kind"],
    mailboxCount,
    quotaMb,
    billingCycle: (values.billingCycle ||
      "monthly") as StalwartPackageInput["billingCycle"],
    description: values.description?.trim() ?? "",
  }
  return submit(values, async () => {
    const path = "/v1/stalwart/packages"
    await api(packageId ? `${path}/${encodeURIComponent(packageId)}` : path, {
      method: packageId ? "PUT" : "POST",
      body: payload,
    })
    revalidateStalwart()
  })
}

export async function cancelPortalSubscription(id: string) {
  return submit({}, () =>
    api(`/v1/portal/subscriptions/${encodeURIComponent(id)}/cancel`, {
      method: "POST",
    })
  )
}

export async function deleteStalwartPackage(
  id: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/stalwart/packages/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateStalwart()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function addCustomerStalwartSub(
  customerId: string,
  input: CustomerStalwartSubscriptionInput,
  requestKey: string
): Promise<
  { ok: true; sub: CustomerStalwartSubscription } | { ok: false; error: string }
> {
  let saved: CustomerStalwartSubscription | null = null
  const res = await submit({}, async () => {
    saved = await api<CustomerStalwartSubscription>(
      `/v1/customers/${encodeURIComponent(customerId)}/stalwart/subscriptions`,
      {
        method: "POST",
        body: input,
        headers: { "Idempotency-Key": requestKey },
      }
    )
    revalidateStalwart(customerId)
  })
  if (res.error || !saved)
    return {
      ok: false,
      error: res.error || "Paket konnte nicht zugewiesen werden.",
    }
  return { ok: true, sub: saved }
}

export async function deleteCustomerStalwartSub(
  customerId: string,
  subId: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(
      `/v1/customers/${encodeURIComponent(customerId)}/stalwart/subscriptions/${encodeURIComponent(subId)}`,
      { method: "DELETE" }
    )
    revalidateStalwart(customerId)
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function createCustomerMailbox(
  customerId: string,
  input: StalwartMailboxInput
): Promise<
  { ok: true; mailbox: StalwartMailbox } | { ok: false; error: string }
> {
  let saved: StalwartMailbox | null = null
  const res = await submit({}, async () => {
    saved = await api<StalwartMailbox>(
      `/v1/customers/${encodeURIComponent(customerId)}/stalwart/mailboxes`,
      { method: "POST", body: input }
    )
    revalidateStalwart(customerId)
  })
  if (res.error || !saved)
    return {
      ok: false,
      error: res.error || "Postfach konnte nicht angelegt werden.",
    }
  return { ok: true, mailbox: saved }
}

export async function deleteCustomerMailbox(
  customerId: string,
  mailboxId: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(
      `/v1/customers/${encodeURIComponent(customerId)}/stalwart/mailboxes/${encodeURIComponent(mailboxId)}`,
      { method: "DELETE" }
    )
    revalidateStalwart(customerId)
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function syncCustomerMailboxes(
  customerId: string
): Promise<
  | { ok: true; overview: CustomerStalwartOverview }
  | { ok: false; error: string }
> {
  let ov: CustomerStalwartOverview | null = null
  const res = await submit({}, async () => {
    ov = await api<CustomerStalwartOverview>(
      `/v1/customers/${encodeURIComponent(customerId)}/stalwart/sync`,
      { method: "POST" }
    )
    revalidateStalwart(customerId)
  })
  if (res.error || !ov)
    return { ok: false, error: res.error || "Synchronisation fehlgeschlagen." }
  return { ok: true, overview: ov }
}

export async function syncStalwartDirectory(): Promise<
  | { ok: true; overview: StalwartDirectoryOverview }
  | { ok: false; error: string }
> {
  let ov: StalwartDirectoryOverview | null = null
  const res = await submit({}, async () => {
    ov = await api<StalwartDirectoryOverview>("/v1/stalwart/sync", {
      method: "POST",
    })
    revalidateStalwart()
  })
  if (res.error || !ov)
    return {
      ok: false,
      error: res.error || "Stalwart-Synchronisation fehlgeschlagen.",
    }
  return { ok: true, overview: ov }
}

export async function createStalwartTenant(_: FormState, form: FormData) {
  const values = read(form, ["name"])
  const input: StalwartTenantInput = { name: values.name ?? "" }
  return submit(values, () =>
    api("/v1/stalwart/tenants", { method: "POST", body: input })
  )
}

export async function createStalwartDomain(_: FormState, form: FormData) {
  const values = read(form, ["name", "description", "customerId"])
  const input: StalwartDomainInput = {
    name: values.name?.trim() ?? "",
    description: values.description?.trim() ?? "",
    customerId: values.customerId || null,
    status: "active",
  }
  return submit(values, async () => {
    await api("/v1/stalwart/domains", { method: "POST", body: input })
    revalidateStalwart(input.customerId ?? undefined)
  })
}

export async function assignStalwartDomain(
  domainId: string,
  customerId: string | null,
  assignDomainMailboxes: boolean
): Promise<
  { ok: true; domain: StalwartDomain } | { ok: false; error: string }
> {
  let saved: StalwartDomain | null = null
  const res = await submit({}, async () => {
    saved = await api<StalwartDomain>(
      `/v1/stalwart/domains/${encodeURIComponent(domainId)}/assign`,
      {
        method: "PUT",
        body: { customerId, assignDomainMailboxes },
      }
    )
    revalidateStalwart(customerId ?? undefined)
  })
  if (res.error || !saved)
    return {
      ok: false,
      error: res.error || "Domain-Zuordnung konnte nicht gespeichert werden.",
    }
  return { ok: true, domain: saved }
}

export async function deleteStalwartDomain(
  domainId: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/stalwart/domains/${encodeURIComponent(domainId)}`, {
      method: "DELETE",
    })
    revalidateStalwart()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function createDirectoryMailbox(_: FormState, form: FormData) {
  const values = read(form, [
    "customerId",
    "email",
    "displayName",
    "aliases",
    "quotaGb",
  ])
  const quotaMb = Math.round(Number(values.quotaGb || "10") * 1024)
  if (!Number.isSafeInteger(quotaMb) || quotaMb < 1024) {
    return {
      error: "Bitte prüfe das Speicherlimit.",
      errors: { quotaGb: "Gib ein Speicherlimit von mindestens 1 GB ein." },
      values,
    }
  }
  const input: StalwartMailboxInput = {
    customerId: values.customerId || null,
    email: values.email?.trim() ?? "",
    displayName: values.displayName?.trim() ?? "",
    password: String(form.get("password") ?? "").trim() || undefined,
    aliases: (values.aliases ?? "")
      .split(/[\n,;]+/)
      .map((alias) => alias.trim())
      .filter(Boolean),
    quotaMb,
    status: "active",
  }
  return submit(values, async () => {
    await api("/v1/stalwart/mailboxes", { method: "POST", body: input })
    revalidateStalwart(input.customerId ?? undefined)
  })
}

export async function assignStalwartMailbox(
  mailboxId: string,
  customerId: string | null
): Promise<
  { ok: true; mailbox: StalwartMailbox } | { ok: false; error: string }
> {
  let saved: StalwartMailbox | null = null
  const res = await submit({}, async () => {
    saved = await api<StalwartMailbox>(
      `/v1/stalwart/mailboxes/${encodeURIComponent(mailboxId)}/assign`,
      {
        method: "PUT",
        body: { customerId },
      }
    )
    revalidateStalwart(customerId ?? undefined)
  })
  if (res.error || !saved)
    return {
      ok: false,
      error: res.error || "Postfach-Zuordnung konnte nicht gespeichert werden.",
    }
  return { ok: true, mailbox: saved }
}

export async function saveMailboxPackage(
  mailboxId: string,
  customerId: string,
  input: StalwartMailboxPackageInput | null
) {
  const result = await submit({}, async () => {
    await api(
      `/v1/stalwart/mailboxes/${encodeURIComponent(mailboxId)}/package`,
      {
        method: input ? "PUT" : "DELETE",
        ...(input ? { body: input } : {}),
      }
    )
    revalidateStalwart(customerId)
    revalidatePath("/portal/[slug]/email", "page")
  })
  return result.error
    ? { ok: false as const, error: result.error }
    : { ok: true as const }
}

export async function deleteDirectoryMailbox(
  mailboxId: string
): Promise<{ ok: true } | { ok: false; error: string }> {
  const res = await submit({}, async () => {
    await api(`/v1/stalwart/mailboxes/${encodeURIComponent(mailboxId)}`, {
      method: "DELETE",
    })
    revalidateStalwart()
  })
  if (res.error) return { ok: false, error: res.error }
  return { ok: true }
}

export async function updateStalwartDomain(
  id: string,
  input: {
    description: string
    status: StalwartDomain["status"]
    memberTenantId: string | null
  }
) {
  return submit({}, async () => {
    await api(`/v1/stalwart/domains/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: input,
    })
    revalidateStalwart()
    revalidatePath("/mail/tenants")
  })
}

export async function updateStalwartTenant(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["name"])
  return submit(values, async () => {
    await api(`/v1/stalwart/tenants/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: { name: values.name ?? "" },
    })
    revalidatePath("/mail/tenants")
    revalidatePath("/mail/domains")
  })
}

export async function getMailboxRules(id: string) {
  try {
    return await api<MailRules>(
      `/v1/stalwart/mailboxes/${encodeURIComponent(id)}/rules`
    )
  } catch {
    return null
  }
}

/** Abwesenheitsnotiz und Weiterleitung als Sieve-Skript nach Stalwart schreiben. */
export async function saveMailboxRules(id: string, rules: MailRules) {
  return submit({}, () =>
    api(`/v1/stalwart/mailboxes/${encodeURIComponent(id)}/rules`, {
      method: "PUT",
      body: rules,
    })
  )
}
