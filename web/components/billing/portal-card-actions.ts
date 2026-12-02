"use server"

import { headers } from "next/headers"
import { redirect } from "next/navigation"

import { api, type CardSetupInput, type CardSetupResult } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { portalRequestOrigin } from "@/lib/portal"
import { submit } from "@/lib/submit"

export async function beginPortalCard(_: FormState, form: FormData) {
  const provider = form.get("provider")
  if (provider !== "stripe" && provider !== "mollie") {
    return { error: "Bitte wähle einen aktiven Zahlungsanbieter." }
  }
  if (form.get("consent") !== "on") {
    return {
      error:
        "Bitte bestätige die automatische Zahlung künftiger Abonnementrechnungen.",
    }
  }
  const legalRevision = form.get("legalRevision")
  if (
    typeof legalRevision !== "string" ||
    !legalRevision ||
    form.get("termsAccepted") !== "on" ||
    form.get("privacyAcknowledged") !== "on"
  ) {
    return {
      error:
        "Bitte akzeptiere die Geschäftsbedingungen und bestätige den Datenschutzhinweis.",
    }
  }
  const origin = portalRequestOrigin((await headers()).get("host"))
  if (!origin)
    return { error: "Die Portaladresse konnte nicht geprüft werden." }

  const input: CardSetupInput = {
    provider,
    returnOrigin: origin,
    consent: true,
    legalRevision,
    termsAccepted: true,
    privacyAcknowledged: true,
  }
  const replaceCardId = form.get("replaceCardId")
  if (typeof replaceCardId === "string" && replaceCardId)
    input.replaceCardId = replaceCardId
  let target = ""
  const status = await submit({}, async () => {
    const setup = await api<CardSetupResult>("/v1/portal/payment-card/setup", {
      method: "POST",
      body: input,
    })
    target = setup.checkoutUrl
  })
  if (!status.ok || !target) return status
  redirect(target)
}

export async function confirmPortalCard(id: string) {
  return submit({}, () =>
    api(`/v1/portal/payment-card/setup/${encodeURIComponent(id)}/confirm`, {
      method: "POST",
    })
  )
}

export async function removePortalCard() {
  return submit({}, () => api("/v1/portal/payment-card", { method: "DELETE" }))
}
