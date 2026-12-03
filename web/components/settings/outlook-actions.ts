"use server"

import { allowed } from "@/lib/allowed"
import { headers } from "next/headers"
import { redirect } from "next/navigation"

import { outlookCallbackPath } from "./outlook-paths"
import {
  api,
  type OutlookCalendar,
  type OutlookMailbox,
  type OutlookSyncResult,
  type OutlookTestResult,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { submit } from "@/lib/submit"

/** Rückleitung nach der Anmeldung; muss in beiden Entra-Apps von Manduo eingetragen sein. */
async function redirectUri() {
  const configured = process.env.APP_ORIGIN
  if (configured) return new URL(outlookCallbackPath, configured).toString()
  const h = await headers()
  const host = h.get("x-forwarded-host") ?? h.get("host") ?? "localhost"
  const proto =
    h.get("x-forwarded-proto") ??
    (host.startsWith("localhost") ? "http" : "https")
  return `${proto}://${host}${outlookCallbackPath}`
}

const OUTLOOK_APPS = [
  "shared",
  "personal",
  "mail_shared",
  "mail_personal",
] as const
export type OutlookAppName = (typeof OUTLOOK_APPS)[number]

/** Leitet zur Anmeldung bei Microsoft; danach kommt der Mitarbeiter über die Rückleitung zurück. */
export async function connectOutlook(app: OutlookAppName): Promise<FormState> {
  app = allowed(app, OUTLOOK_APPS)
  const out: { url?: string } = {}
  const state = await submit({}, async () => {
    const res = await api<{ url: string }>("/v1/integrations/outlook/connect", {
      method: "POST",
      body: { redirectUri: await redirectUri(), app },
    })
    out.url = res.url
    return res
  })
  if (!state.ok || !out.url) return state
  redirect(out.url)
}

/** Zeigt den Grund eines fehlgeschlagenen Tests statt einer allgemeinen Meldung. */
async function test(path: string, fallback: string): Promise<FormState> {
  const out: { res?: OutlookTestResult } = {}
  const state = await submit({}, async () => {
    out.res = await api<OutlookTestResult>(path, { method: "POST" })
    return out.res
  })
  if (state.ok && out.res && !out.res.ok) {
    return { error: out.res.error || fallback }
  }
  return state
}

export async function disconnectOutlookApp(
  app: OutlookAppName
): Promise<FormState> {
  app = allowed(app, ["shared", "personal"] as const)
  return submit({}, () =>
    api(`/v1/integrations/outlook/apps/${app}`, { method: "DELETE" })
  )
}

export async function addOutlookMailbox(
  mailbox: OutlookMailbox
): Promise<FormState> {
  return submit({}, () =>
    api<OutlookCalendar>("/v1/integrations/outlook/calendars", {
      method: "POST",
      body: {
        mailbox: mailbox.mail,
        displayName: mailbox.displayName,
        graphId: mailbox.id,
      },
    })
  )
}

export async function searchOutlookMailboxes(
  query: string
): Promise<{ items: OutlookMailbox[]; error?: string }> {
  try {
    return await api<{ items: OutlookMailbox[] }>(
      `/v1/integrations/outlook/mailboxes?q=${encodeURIComponent(query.slice(0, 100))}`
    )
  } catch {
    return { items: [], error: "Postfächer konnten nicht geladen werden." }
  }
}

export async function testOutlookShared(): Promise<FormState> {
  return test(
    "/v1/integrations/outlook/apps/shared/test",
    "Anmeldung des Dienstkontos fehlgeschlagen."
  )
}

export async function testOutlookCalendar(id: string): Promise<FormState> {
  return test(
    `/v1/integrations/outlook/calendars/${encodeURIComponent(id)}/test`,
    "Kalender konnte nicht gelesen werden."
  )
}

export async function removeOutlookCalendar(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/integrations/outlook/calendars/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}

export async function syncBookingToOutlook(id: string): Promise<FormState> {
  const out: { res?: OutlookSyncResult } = {}
  const state = await submit({}, async () => {
    out.res = await api<OutlookSyncResult>(
      `/v1/bookings/${encodeURIComponent(id)}/outlook-sync`,
      { method: "POST" }
    )
    return out.res
  })
  if (state.ok && out.res?.status === "failed") {
    return {
      error: out.res.error || "Übertragung nach Outlook fehlgeschlagen.",
    }
  }
  return state
}

const MAIL_PURPOSES = [
  "default",
  "accounting",
  "sales",
  "support",
  "documents",
  "booking",
] as const
export type OutlookMailPurposeKey = (typeof MAIL_PURPOSES)[number]

export async function searchOutlookMailMailboxes(
  query: string
): Promise<{ items: OutlookMailbox[]; error?: string }> {
  try {
    return await api<{ items: OutlookMailbox[] }>(
      `/v1/integrations/outlook/mail/mailboxes?q=${encodeURIComponent(query.slice(0, 100))}`
    )
  } catch {
    return { items: [], error: "Postfächer konnten nicht geladen werden." }
  }
}

/** Weist einem Bereich eine Shared Mailbox als Absender zu. */
export async function setOutlookMailSender(
  purpose: OutlookMailPurposeKey,
  mailbox: OutlookMailbox
): Promise<FormState> {
  purpose = allowed(purpose, MAIL_PURPOSES)
  return submit({}, () =>
    api(`/v1/integrations/outlook/mail/senders/${purpose}`, {
      method: "PUT",
      body: {
        mailbox: mailbox.mail,
        displayName: mailbox.displayName,
        graphId: mailbox.id,
      },
    })
  )
}

export async function removeOutlookMailSender(
  purpose: OutlookMailPurposeKey
): Promise<FormState> {
  purpose = allowed(purpose, MAIL_PURPOSES)
  return submit({}, () =>
    api(`/v1/integrations/outlook/mail/senders/${purpose}`, {
      method: "DELETE",
    })
  )
}

export async function removeOutlookMailAccount(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/integrations/outlook/mail/accounts/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}

/** Speichert die HTML-Signatur eines Bereichs-Postfachs oder des eigenen Postfachs. */
/** Wofür der Signatur-Editor speichert: Bereichs-Postfach, eigenes Postfach oder rechtliche Fußzeile. */
export type MailSignatureTarget =
  | { purpose: OutlookMailPurposeKey }
  | { account: string }
  | { legalFooter: true }

export async function saveMailSignature(
  target: MailSignatureTarget,
  html: string
): Promise<FormState> {
  const path =
    "legalFooter" in target
      ? "/v1/integrations/outlook/mail/legal-footer"
      : "purpose" in target
        ? `/v1/integrations/outlook/mail/senders/${allowed(target.purpose, MAIL_PURPOSES)}/signature`
        : `/v1/integrations/outlook/mail/accounts/${encodeURIComponent(target.account)}/signature`
  return submit({}, () => api(path, { method: "PUT", body: { html } }))
}

/** Verwirft die eigene rechtliche Fußzeile; danach gilt wieder die Standard-Fußzeile. */
export async function resetMailLegalFooter(): Promise<FormState> {
  return saveMailSignature({ legalFooter: true }, "")
}

/**
 * Testmail mit Signatur; ohne Adresse an den angemeldeten Mitarbeiter. Die rechtliche Fußzeile
 * prüft eine Testmail aus dem allgemeinen Postfach.
 */
export async function sendMailTest(
  target: MailSignatureTarget,
  to: string
): Promise<FormState> {
  if ("legalFooter" in target) target = { purpose: "default" }
  const path =
    "purpose" in target
      ? `/v1/integrations/outlook/mail/senders/${allowed(target.purpose, MAIL_PURPOSES)}/test`
      : `/v1/integrations/outlook/mail/accounts/${encodeURIComponent(target.account)}/test`
  const out: { res?: OutlookTestResult } = {}
  const state = await submit({ to }, async () => {
    out.res = await api<OutlookTestResult>(path, {
      method: "POST",
      body: { to: to.trim() },
    })
    return out.res
  })
  if (state.ok && out.res && !out.res.ok) {
    return { error: out.res.error || "Testmail konnte nicht gesendet werden." }
  }
  return state
}

export async function setMailInboxSync(
  purpose: OutlookMailPurposeKey,
  sync: boolean,
  intervalMinutes?: number
): Promise<FormState> {
  purpose = allowed(purpose, MAIL_PURPOSES)
  return submit({}, () =>
    api(`/v1/integrations/outlook/mail/senders/${purpose}/inbox`, {
      method: "PUT",
      body: { sync, ...(intervalMinutes && { intervalMinutes }) },
    })
  )
}

/** Abrufintervall für „Eingang mitlesen“ aus dem Formular. */
export async function saveMailInboxInterval(
  purpose: OutlookMailPurposeKey,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const minutes = Number(form.get("intervalMinutes"))
  if (!Number.isInteger(minutes) || minutes < 1 || minutes > 1440) {
    return { errors: { intervalMinutes: "Zwischen 1 und 1440 Minuten." } }
  }
  return setMailInboxSync(purpose, true, minutes)
}

/** Absendername im Kopf der E-Mail, etwa „Buchhaltung von Benouarets DigITal“. */
export async function saveMailSenderName(
  target: { purpose: OutlookMailPurposeKey } | { account: string },
  _: FormState,
  form: FormData
): Promise<FormState> {
  const displayName = String(form.get("displayName") ?? "")
  const path =
    "purpose" in target
      ? `/v1/integrations/outlook/mail/senders/${allowed(target.purpose, MAIL_PURPOSES)}/name`
      : `/v1/integrations/outlook/mail/accounts/${encodeURIComponent(target.account)}/name`
  return submit({ displayName }, () =>
    api(path, { method: "PUT", body: { displayName } })
  )
}
