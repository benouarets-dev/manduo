import type { NextRequest } from "next/server"

import { portalAccess } from "@/lib/api"
import { env, oidcEnabled, requestOrigin } from "@/lib/auth/env"
import { authRedirect } from "@/lib/auth/http"
import {
  getSession,
  selectCustomer,
  sessionCookie,
  validCode,
} from "@/lib/auth/session"

export async function POST(request: NextRequest) {
  const origin = oidcEnabled() && requestOrigin(request.headers.get("host"))
  if (
    !origin ||
    origin === env.origin ||
    request.headers.get("origin") !== origin
  ) {
    return new Response(null, { status: 403 })
  }
  const key = request.cookies.get(sessionCookie())?.value
  if (!validCode(key)) return new Response(null, { status: 401 })
  const session = await getSession(origin, key)
  if (!session) return new Response(null, { status: 401 })
  const customer = (await request.formData()).get("customer")
  const choices = await portalAccess(session.accessToken)
  if (
    typeof customer !== "string" ||
    !choices.some(({ id }) => id === customer)
  ) {
    return new Response(null, { status: 403 })
  }
  await selectCustomer(origin, key, customer)
  return authRedirect(new URL("/", origin))
}
