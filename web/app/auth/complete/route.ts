import type { NextRequest } from "next/server"

import { acceptOidcInvitation, portalAccess, ApiError } from "@/lib/api"
import { env, oidcEnabled, requestOrigin } from "@/lib/auth/env"
import { authError, authRedirect } from "@/lib/auth/http"
import {
  browserCookie,
  cookieOptions,
  save,
  sessionCookie,
  SESSION_SECONDS,
  take,
  validCode,
  type Session,
} from "@/lib/auth/session"

export async function GET(request: NextRequest) {
  const origin = oidcEnabled() && requestOrigin(request.headers.get("host"))
  if (!origin || origin === env.origin)
    return new Response(null, { status: 404 })
  const browser = request.cookies.get(browserCookie())?.value
  if (!validCode(browser)) return authError(origin, "sign-in")

  const handoff = await take<{
    session: Session
    next: string
    invitation?: string
  }>("handoff", origin, request.nextUrl.searchParams.get("code"), browser)
  if (!handoff) return authError(origin, "sign-in")

  const { session, invitation } = handoff
  try {
    if (invitation) {
      session.customer = (
        await acceptOidcInvitation(
          invitation,
          session.accessToken,
          session.idToken
        )
      ).customerId
    } else {
      const choices = await portalAccess(session.accessToken)
      if (choices.length === 1) session.customer = choices[0].id
    }
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    if (invitation) return authError(origin, "invitation")
    if (error.problem.status !== 403) throw error
  }
  const key = await save("session", origin, session, SESSION_SECONDS)
  const response = authRedirect(new URL(handoff.next, origin))
  response.cookies.set(sessionCookie(), key, cookieOptions(SESSION_SECONDS))
  response.cookies.set(browserCookie(), "", cookieOptions(0))
  return response
}
