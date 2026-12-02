"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  ApiError,
  type DocuSealSubmission,
  type Me,
  type SigningPreferences,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

type SignerPayload = {
  name: string
  email: string
  role: string
}

export async function createDocuSealSubmission(
  documentId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "provider",
    "version",
    "title",
    "signatureLevel",
    "message",
    "signersJson",
  ])
  const sendEmail = form.get("sendEmail") === "on"
  const ordered = form.get("ordered") === "on"
  let signers: SignerPayload[] = []
  try {
    const parsed = JSON.parse(values.signersJson || "[]")
    if (Array.isArray(parsed)) {
      signers = parsed
        .map((item) => ({
          name: String(item?.name ?? "").trim(),
          email: String(item?.email ?? "").trim(),
          role: String(item?.role ?? "").trim(),
        }))
        .filter((s) => s.name !== "" || s.email !== "")
    }
  } catch {
    return {
      error: "Ungültige Liste der Unterzeichnenden.",
      values,
    }
  }
  if (signers.length === 0) {
    return {
      error: "Mindestens eine unterzeichnende Person angeben.",
      values,
    }
  }
  const version = Number(values.version || 0)
  return submit(values, () =>
    api<DocuSealSubmission>(
      `/v1/documents/${encodeURIComponent(documentId)}/docuseal-submissions`,
      {
        method: "POST",
        body: {
          provider: values.provider || "manduo",
          version: Number.isFinite(version) && version > 0 ? version : 0,
          title: values.title,
          signatureLevel: values.signatureLevel || "ses",
          message: values.message,
          sendEmail,
          signers,
          ordered,
        },
      }
    )
  )
}

/** Werte der Ausfüllfelder aus dem Formular (Felder `value.<schlüssel>`). */
function fieldValuesOf(form: FormData, values: Record<string, string>) {
  const fieldValues: Record<string, string> = {}
  for (const [key, value] of form) {
    if (key.startsWith("value.") && typeof value === "string") {
      fieldValues[key.slice(6)] = value
      values[key] = value
    }
  }
  return fieldValues
}

/** Selbst unterschreiben: Anfrage mit der eigenen Person als einziger Partei, sofort signiert. */
export async function selfSignDocument(
  documentId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["signerName", "role"])
  const fieldValues = fieldValuesOf(form, values)
  return submit(values, async () => {
    const me = await api<Me>("/v1/me")
    const created = await api<DocuSealSubmission>(
      `/v1/documents/${encodeURIComponent(documentId)}/docuseal-submissions`,
      {
        method: "POST",
        body: {
          provider: "manduo",
          version: 0,
          title: "",
          signatureLevel: "ses",
          message: "",
          sendEmail: false,
          signers: [
            { name: values.signerName, email: me.email, role: values.role },
          ],
        },
      }
    )
    const signed = await api<DocuSealSubmission>(
      `/v1/docuseal/submissions/${encodeURIComponent(created.id)}/sign`,
      {
        method: "POST",
        body: {
          signerName: values.signerName,
          signerEmail: me.email,
          accept: true,
          fieldValues,
        },
      }
    )
    revalidatePath(`/documents/${documentId}`)
    return signed
  })
}

export async function saveSigningPreferences(
  documentId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["completionMessage", "redirectUrl"])
  const roles = form.getAll("recipientRole").map(String)
  const names = form.getAll("recipientName").map(String)
  const emails = form.getAll("recipientEmail").map(String)
  return submit(values, async () => {
    const res = await api<SigningPreferences>(
      `/v1/documents/${encodeURIComponent(documentId)}/signing-preferences`,
      {
        method: "PUT",
        body: {
          recipients: roles.map((role, i) => ({
            role,
            name: names[i] ?? "",
            email: emails[i] ?? "",
          })),
          ordered: form.get("ordered") === "on",
          completionMessage: values.completionMessage,
          redirectUrl: values.redirectUrl,
        },
      }
    )
    revalidatePath(`/documents/${documentId}`)
    return res
  })
}

export async function signNativeSubmission(
  submissionId: string,
  portal: boolean,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["signerName", "signerEmail", "decision"])
  const accept = values.decision !== "decline"
  const fieldValues = fieldValuesOf(form, values)
  const prefix = portal ? "/v1/portal" : "/v1"
  return submit(values, () =>
    api<DocuSealSubmission>(
      `${prefix}/docuseal/submissions/${encodeURIComponent(submissionId)}/sign`,
      {
        method: "POST",
        body: {
          signerName: values.signerName,
          signerEmail: values.signerEmail,
          accept,
          fieldValues,
        },
      }
    )
  )
}

/** Nur der Ortsname zu GPS-Koordinaten (Nominatim/OpenStreetMap oder MANDUO_GEOCODER_URL). */
export async function placeName(
  portal: boolean,
  lat: number,
  lon: number
): Promise<string | null> {
  if (
    !Number.isFinite(lat) ||
    !Number.isFinite(lon) ||
    Math.abs(lat) > 90 ||
    Math.abs(lon) > 180
  )
    return null
  const geocoder =
    process.env.MANDUO_GEOCODER_URL ??
    "https://nominatim.openstreetmap.org/reverse"
  if (!geocoder) return null
  // Nur für angemeldete Personen, die signieren dürfen.
  try {
    await api(`${portal ? "/v1/portal" : "/v1"}/docuseal/submissions`)
  } catch (error) {
    if (error instanceof ApiError) return null
    throw error
  }
  const query = new URLSearchParams({
    format: "jsonv2",
    lat: lat.toFixed(4),
    lon: lon.toFixed(4),
    zoom: "10",
    addressdetails: "1",
    "accept-language": "de",
  })
  try {
    const res = await fetch(`${geocoder}?${query}`, {
      headers: { "User-Agent": "Manduo (Signatur, Ortsangabe)" },
      signal: AbortSignal.timeout(5000),
      cache: "no-store",
    })
    if (!res.ok) return null
    const { address } = (await res.json()) as {
      address?: Record<string, string | undefined>
    }
    const name =
      address?.city ??
      address?.town ??
      address?.village ??
      address?.municipality ??
      address?.hamlet
    return name ? name.slice(0, 100) : null
  } catch {
    return null
  }
}
