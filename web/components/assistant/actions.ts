"use server"

import { revalidatePath } from "next/cache"
import { cookies } from "next/headers"

import { api, ApiError, type Schemas } from "@/lib/api"

import {
  assistantModeCookie,
  parseAssistantMode,
  type AssistantMode,
} from "./mode"

export type Session = Schemas["AssistantSession"]
export type Detail = Schemas["AssistantDetail"]
export type AssistantEvent = Schemas["AssistantEvent"]
export type AssistantStatus = Schemas["AssistantStatus"]

type Result<T> =
  | { ok: true; data: T }
  | { ok: false; error: string; errors?: Record<string, string> }

const messages: Record<string, string> = {
  assistant_inactive:
    "Der KI-Assistent ist nicht gebucht. Du kannst ihn unter Einstellungen → Abo hinzubuchen.",
  assistant_limit_reached:
    "Das monatliche Nutzungslimit des KI-Assistenten ist erreicht.",
  assistant_unavailable: "Der KI-Dienst ist gerade nicht angebunden.",
  assistant_sandbox: "Im Testmodus steht der KI-Assistent nicht zur Verfügung.",
  assistant_requires_user:
    "Aufträge an den Assistenten brauchen eine angemeldete Person.",
  assistant_state:
    "Der Auftrag hat sich inzwischen geändert. Die Ansicht lädt neu.",
  not_found: "Der Auftrag existiert nicht mehr.",
  forbidden: "Dafür fehlt dir die Berechtigung.",
  validation_failed: "Bitte prüfe deine Eingabe.",
}

async function call<T>(send: () => Promise<T>): Promise<Result<T>> {
  try {
    return { ok: true, data: await send() }
  } catch (error) {
    if (!(error instanceof ApiError)) {
      console.error(error)
      return { ok: false, error: "Die API ist nicht erreichbar." }
    }
    const { code, errors } = error.problem
    return {
      ok: false,
      error:
        (errors && Object.values(errors)[0]) ??
        messages[code] ??
        "Das hat nicht funktioniert.",
      errors: errors ?? undefined,
    }
  }
}

const path = (id: string, suffix = "") =>
  `/v1/assistant/sessions/${encodeURIComponent(id)}${suffix}`

export async function startAssistant(message: string, page: string) {
  const result = await call(() =>
    api<Session>("/v1/assistant/sessions", {
      method: "POST",
      body: { message, page },
    })
  )
  if (result.ok) revalidatePath("/assistant")
  return result
}

export async function sendAssistantMessage(
  id: string,
  message: string,
  page: string
) {
  return call(() =>
    api<Session>(path(id, "/messages"), {
      method: "POST",
      body: { message, page },
    })
  )
}

export async function answerAssistant(id: string, answer: string) {
  return call(() =>
    api<Session>(path(id, "/answer"), { method: "POST", body: { answer } })
  )
}

export async function decideAssistant(
  id: string,
  approve: boolean,
  note = "",
  changes: Record<string, string> = {}
) {
  return call(() =>
    api<Session>(path(id, "/approval"), {
      method: "POST",
      body: { approve, note, changes },
    })
  )
}

export async function cancelAssistant(id: string) {
  return call(() => api<Session>(path(id, "/cancel"), { method: "POST" }))
}

export async function deleteAssistantSession(id: string) {
  const result = await call(() => api<null>(path(id), { method: "DELETE" }))
  if (result.ok) revalidatePath("/assistant")
  return result
}

export async function listAssistantSessions() {
  return call(async () => {
    const { items } = await api<{ items: Session[] }>("/v1/assistant/sessions")
    return items
  })
}

export async function getAssistantStatus() {
  return call(() => api<AssistantStatus>("/v1/assistant/status"))
}

export async function getAssistantSession(id: string) {
  return call(() => api<Detail>(path(id)))
}

/** Speichert die Anzeige des Assistenten (unten rechts, Seitenleiste, aus) für diesen Browser. */
export async function setAssistantMode(mode: AssistantMode) {
  const value = parseAssistantMode(mode)
  ;(await cookies()).set(assistantModeCookie, value, {
    path: "/",
    maxAge: 60 * 60 * 24 * 365,
    sameSite: "lax",
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
  })
  revalidatePath("/", "layout")
}
