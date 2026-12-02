import { NextResponse } from "next/server"

import { api, ApiError } from "@/lib/api"
import { getPortalMe, portalRequestOrigin } from "@/lib/portal"

export async function GET(request: Request) {
  const origin = portalRequestOrigin(request.headers.get("host"))
  if (!origin) return new Response(null, { status: 404 })

  const target = new URL("/billing/payment-method", origin)
  const id = new URL(request.url).searchParams.get("setup")
  if (id && /^[0-9a-f-]{36}$/i.test(id)) {
    try {
      const me = await getPortalMe()
      if (me?.contact.role === "admin") {
        await api(
          `/v1/portal/payment-card/setup/${encodeURIComponent(id)}/confirm`,
          { method: "POST" }
        )
        target.searchParams.set("card", "confirmed")
        target.searchParams.set("setup", id)
      }
    } catch (error) {
      if (!(error instanceof ApiError) || error.problem.status !== 404) {
        target.searchParams.set(
          "card",
          error instanceof ApiError &&
            error.problem.code === "payment_card_pending"
            ? "ausstehend"
            : "fehler"
        )
        target.searchParams.set("setup", id)
      }
    }
  }
  return NextResponse.redirect(target, 303)
}
