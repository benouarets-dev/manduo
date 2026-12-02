import type { NextRequest } from "next/server"
import { redirect } from "next/navigation"

import { api, ApiError, type OutlookConnectOutcome } from "@/lib/api"

/** Rückleitung der Microsoft-Anmeldung: löst den Code ein und verbindet das Konto. */
export async function GET(request: NextRequest) {
  const params = request.nextUrl.searchParams
  const target = new URLSearchParams({ tab: "calendar" })
  try {
    const outcome = await api<OutlookConnectOutcome>(
      "/v1/integrations/outlook/callback",
      {
        method: "POST",
        body: {
          state: params.get("state") ?? "",
          code: params.get("code") ?? "",
          error: params.get("error") ?? "",
          errorDescription: params.get("error_description") ?? "",
        },
      }
    )
    target.set("outlook", outcome.app)
    if (outcome.app.startsWith("mail_")) target.set("tab", "email")
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    target.set(
      "outlook_error",
      error.problem.errors?.connect ??
        "Outlook konnte nicht verbunden werden. Bitte erneut versuchen."
    )
  }
  redirect(`/integrations?${target}`)
}
