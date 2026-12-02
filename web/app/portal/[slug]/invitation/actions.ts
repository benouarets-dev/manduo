"use server"

import { cookies } from "next/headers"

import {
  ApiError,
  customerCookie,
  devSubjectCookie,
  acceptInvitation,
} from "@/lib/api"
import type { FormState } from "@/lib/form"

export async function accept(_: FormState, form: FormData): Promise<FormState> {
  const token = String(form.get("token") ?? "")
  const subject = String(form.get("subject") ?? "").trim()
  if (!/^[a-z0-9._-]{1,50}$/.test(subject)) {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors: {
        subject: "Erlaubt sind a–z, 0–9, Punkt, Binde- und Unterstrich.",
      },
      values: { subject },
    }
  }
  let customer: string
  try {
    customer = (await acceptInvitation(token, subject)).customerId
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    return {
      error:
        error.problem.code === "already_member"
          ? "Diese Identität gehört bereits zu diesem Kunden."
          : "Die Einladung ist ungültig oder abgelaufen.",
      values: { subject },
    }
  }
  const jar = await cookies()
  const options = { httpOnly: true, sameSite: "lax", path: "/" } as const
  jar.set(devSubjectCookie, subject, options)
  jar.set(customerCookie, customer, options)
  // redirect() würde die Zielseite intern ohne den Host des Portals laden.
  return { ok: true }
}
