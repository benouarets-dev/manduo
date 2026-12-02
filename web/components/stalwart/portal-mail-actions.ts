"use server"

import { api, ApiError, type Schemas } from "@/lib/api"
import { submit } from "@/lib/submit"

const storagePath = "/v1/portal/mail-storage"
const passwordPath = (mailbox: string) =>
  `/v1/portal/mailboxes/${encodeURIComponent(mailbox)}/app-passwords`

async function mailAction<T>(
  send: () => Promise<T>,
  options?: { refreshOnSuccess?: boolean }
) {
  let data: T | undefined
  const result = await submit(
    {},
    async () => {
      data = await send()
    },
    undefined,
    options
  )
  return result.error
    ? {
        ok: false as const,
        error: Object.values(result.errors ?? {})[0] ?? result.error,
      }
    : { ok: true as const, data }
}

export async function readMailboxPasswords(id: string) {
  return mailAction(() => api<Schemas["MailboxAppPasswords"]>(passwordPath(id)))
}

export async function createMailboxPassword(id: string, description: string) {
  return mailAction(() =>
    api<Schemas["CreatedMailboxAppPassword"]>(passwordPath(id), {
      method: "POST",
      body: { description },
    })
  )
}

export async function revokeMailboxPassword(id: string, password: string) {
  return mailAction(() =>
    api(`${passwordPath(id)}/${encodeURIComponent(password)}`, {
      method: "DELETE",
    })
  )
}

export async function requestMailboxStorage(
  mailboxId: string,
  packageId: string
) {
  return mailAction(() =>
    api<Schemas["MailboxStorageOrder"]>(storagePath, {
      method: "POST",
      body: { mailboxId, packageId },
    })
  )
}

export async function previewStorage(id: string) {
  return mailAction(() =>
    api<Schemas["MailboxStorageQuote"]>(
      `${storagePath}/${encodeURIComponent(id)}/checkout`
    )
  )
}

export async function confirmStorage(
  id: string,
  quote: Schemas["MailboxStorageQuote"]
) {
  return mailAction(() =>
    api(`${storagePath}/${encodeURIComponent(id)}/checkout`, {
      method: "POST",
      body: quote,
    })
  )
}

export async function rejectStorage(id: string) {
  return mailAction(() =>
    api(`${storagePath}/${encodeURIComponent(id)}/reject`, { method: "POST" })
  )
}

export async function createPortalMailbox(
  input: Schemas["PortalMailboxInput"]
) {
  return mailAction(() =>
    api<Schemas["PortalMailboxCredential"]>("/v1/portal/mailboxes", {
      method: "POST",
      body: input,
    })
  )
}

export async function resetPortalMailboxPassword(id: string) {
  return mailAction(() =>
    api<Schemas["PortalMailboxCredential"]>(
      `/v1/portal/mailboxes/${encodeURIComponent(id)}/reset-password`,
      { method: "POST" }
    )
  )
}

const marketplacePath = "/v1/portal/mail-marketplace"

/** Warenkorb-Einträge mit diesem Präfix sind Druckguthaben, alle anderen Mail-Pakete. */
const creditPrefix = "credit:"

export async function previewMailMarketplaceCart(cartIds: string[]) {
  const query = new URLSearchParams()
  for (const id of cartIds) {
    if (id.startsWith(creditPrefix)) {
      query.append("creditPackId", id.slice(creditPrefix.length))
    } else {
      query.append("packageId", id)
    }
  }
  return mailAction(
    () =>
      api<Schemas["MarketplaceCartQuote"]>(
        `${marketplacePath}/cart/checkout?${query}`
      ),
    { refreshOnSuccess: false }
  )
}

export async function purchaseMailMarketplaceCart(
  quote: Schemas["MarketplaceCartQuote"],
  requestKey: string
) {
  let rejected = false
  const result = await mailAction(async () => {
    try {
      return await api<Schemas["MarketplaceCartOrders"]>(
        `${marketplacePath}/cart/checkout`,
        {
          method: "POST",
          body: quote,
          headers: { "Idempotency-Key": requestKey },
        }
      )
    } catch (error) {
      if (error instanceof ApiError) {
        const { code, status } = error.problem
        rejected =
          status >= 400 &&
          status < 500 &&
          status !== 401 &&
          status !== 403 &&
          status !== 408 &&
          status !== 429 &&
          code !== "idempotency_key_reused"
      }
      throw error
    }
  })
  return { ...result, rejected }
}

export async function assignMailMarketplace(order: string, mailboxId: string) {
  return mailAction(() =>
    api(`${marketplacePath}/orders/${encodeURIComponent(order)}/assignment`, {
      method: "PUT",
      body: { mailboxId },
    })
  )
}

export async function setPortalMailboxLicense(
  id: string,
  subscriptionId: string | null
) {
  return mailAction(() =>
    api(`/v1/portal/mailboxes/${encodeURIComponent(id)}/license`, {
      method: subscriptionId ? "PUT" : "DELETE",
      ...(subscriptionId ? { body: { subscriptionId } } : {}),
    })
  )
}
