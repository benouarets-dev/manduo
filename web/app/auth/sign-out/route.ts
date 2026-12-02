import type { NextRequest } from "next/server"
import { tokenRevocation } from "openid-client"

import { env, oidcEnabled, requestOrigin } from "@/lib/auth/env"
import { authRedirect } from "@/lib/auth/http"
import { oidc, signOutUrl } from "@/lib/auth/oidc"
import { cookieOptions, retireSession, sessionCookie } from "@/lib/auth/session"

export async function POST(request: NextRequest) {
  const origin = oidcEnabled() && requestOrigin(request.headers.get("host"))
  if (!origin || request.headers.get("origin") !== origin) {
    return new Response(null, { status: 403 })
  }
  const session = await retireSession(
    origin,
    request.cookies.get(sessionCookie())?.value
  )
  if (session?.refreshToken) {
    await oidc()
      .then((config) => tokenRevocation(config, session.refreshToken!))
      .catch(() => {})
  }
  const destination = await signOutUrl().catch(() => new URL("/", env.origin))
  const response = authRedirect(destination)
  response.cookies.set(sessionCookie(), "", cookieOptions(0))
  return response
}
