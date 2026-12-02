import "server-only"

import { cache } from "react"

import { api, ApiError, type PortalMe } from "@/lib/api"
import { devEnabled, oidcEnabled, requestOrigin } from "@/lib/auth/env"
import { portalSlug } from "@/lib/hosts"

export function portalRequestOrigin(host: string | null) {
  if (!host || !portalSlug(host)) return null
  if (oidcEnabled()) return requestOrigin(host)
  return devEnabled() ? `http://${host}` : null
}

/** `null`, wenn kein gültiger Zugang zum Portal besteht. */
export const getPortalMe = cache(async () => {
  try {
    return await api<PortalMe>("/v1/portal/me")
  } catch (error) {
    if (error instanceof ApiError && error.problem.status < 500) return null
    throw error
  }
})

/** Wer anfragen und beauftragen darf; maßgeblich prüft die API. */
export function canOrder({ contact }: PortalMe) {
  return ["admin", "employee"].includes(contact.role)
}

/** Einfache Mitarbeiter sehen keine Rechnungen; maßgeblich prüft die API. */
export function canSeeInvoices({ contact }: PortalMe) {
  return contact.role !== "employee"
}
