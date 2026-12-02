import type { NextRequest } from "next/server"
import { authorizationCodeGrant } from "openid-client"
import { verifyStaffSession } from "@/lib/api"

import { env, oidcEnabled, requestOrigin } from "@/lib/auth/env"
import { authError, authRedirect } from "@/lib/auth/http"
import {
  callbackUrl,
  isOidcUnavailable,
  oidc,
  sessionOf,
} from "@/lib/auth/oidc"
import {
  cookieOptions,
  HANDOFF_SECONDS,
  pendingCookie,
  save,
  sessionCookie,
  SESSION_SECONDS,
  take,
  type Pending,
} from "@/lib/auth/session"

export async function GET(request: NextRequest) {
  if (
    !oidcEnabled() ||
    requestOrigin(request.headers.get("host")) !== env.origin
  ) {
    return new Response(null, { status: 404 })
  }
  const key = request.cookies.get(pendingCookie())?.value
  const state = request.nextUrl.searchParams.get("state")
  const pending =
    state && (await take<Pending>("pending", env.origin, key, state))
  if (!pending) return authError(env.origin, "sign-in")

  const url = new URL(callbackUrl())
  url.search = request.nextUrl.search
  let response
  try {
    const tokens = await authorizationCodeGrant(await oidc(), url, {
      pkceCodeVerifier: pending.verifier,
      expectedState: pending.state,
      expectedNonce: pending.nonce,
      idTokenExpected: true,
    })
    const session = sessionOf(tokens)
    if (
      !pending.selectOrganization &&
      session.organization !== pending.organization
    ) {
      throw new Error(
        "ID token organization does not match the requested tenant"
      )
    }
    if (pending.browser) {
      const code = await save(
        "handoff",
        pending.origin,
        { session, next: pending.next, invitation: pending.invitation },
        HANDOFF_SECONDS,
        pending.browser
      )
      const destination = new URL("/auth/complete", pending.origin)
      destination.searchParams.set("code", code)
      response = authRedirect(destination)
    } else {
      await verifyStaffSession(session)
      const sessionID = await save(
        "session",
        env.origin,
        session,
        SESSION_SECONDS
      )
      response = authRedirect(new URL(pending.next, env.origin))
      response.cookies.set(
        sessionCookie(),
        sessionID,
        cookieOptions(SESSION_SECONDS)
      )
    }
  } catch (error) {
    // Nur Fehlerart und Meldung (etwa "unauthenticated" der API), nie Tokens: ohne sie bleibt
    // „Anmeldung unterbrochen“ im Betrieb unerklärlich.
    console.error(
      "sign-in callback failed:",
      error instanceof Error ? `${error.name}: ${error.message}` : String(error)
    )
    response = authError(
      pending.origin,
      isOidcUnavailable(error) ? "unavailable" : "sign-in"
    )
  }
  response.cookies.set(pendingCookie(), "", cookieOptions(0))
  return response
}
