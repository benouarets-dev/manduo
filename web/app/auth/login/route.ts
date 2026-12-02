import type { NextRequest } from "next/server"

import { env, localPath, oidcEnabled, requestOrigin } from "@/lib/auth/env"
import { authError, authRedirect } from "@/lib/auth/http"
import { isOidcUnavailable, oidc, startSignIn } from "@/lib/auth/oidc"
import {
  browserCookie,
  cookieOptions,
  FLOW_SECONDS,
  opaqueCode,
  pendingCookie,
  save,
  take,
  validCode,
  type Flow,
} from "@/lib/auth/session"
import { getPortal, load, staffPortal } from "@/lib/api"
import { portalSlug } from "@/lib/hosts"

async function beginPortal(
  origin: string,
  flow: Omit<Flow, "origin" | "browser">
) {
  const slug = portalSlug(new URL(origin).host)
  if (!slug) return new Response(null, { status: 404 })
  const { organizationId } = await load(getPortal(slug))
  const browser = opaqueCode()
  const entry = await save(
    "entry",
    env.origin,
    {
      ...flow,
      origin,
      browser,
      organization: organizationId,
      register: flow.register && !organizationId,
    },
    60
  )
  const url = new URL("/auth/login", env.origin)
  url.searchParams.set("flow", entry)
  const response = authRedirect(url)
  response.cookies.set(browserCookie(), browser, cookieOptions(FLOW_SECONDS))
  return response
}

export async function GET(request: NextRequest) {
  const origin = oidcEnabled() && requestOrigin(request.headers.get("host"))
  if (!origin) return new Response(null, { status: 404 })
  const next = localPath(request.nextUrl.searchParams.get("next"))
  if (origin !== env.origin) return beginPortal(origin, { next })

  // Check discovery before consuming the one-time portal handoff.
  try {
    await oidc()
  } catch (error) {
    if (!isOidcUnavailable(error)) throw error
    return authError(origin, "unavailable")
  }
  const entry = request.nextUrl.searchParams.get("flow")
  const flow = entry
    ? await take<Flow>("entry", origin, entry)
    : {
        origin,
        next,
        organization: (await staffPortal())?.organizationId,
        selectOrganization: !process.env.MANDUO_TENANT_SLUG,
      }
  if (!flow) return new Response(null, { status: 400 })
  const { url, pending } = await startSignIn(flow)
  const key = await save(
    "pending",
    origin,
    pending,
    FLOW_SECONDS,
    pending.state
  )
  const response = authRedirect(url)
  response.cookies.set(pendingCookie(), key, cookieOptions(FLOW_SECONDS))
  return response
}

export async function POST(request: NextRequest) {
  const origin = oidcEnabled() && requestOrigin(request.headers.get("host"))
  if (
    !origin ||
    origin === env.origin ||
    request.headers.get("origin") !== origin
  ) {
    return new Response(null, { status: 403 })
  }
  const form = await request.formData()
  const invitation = form.get("token")
  if (typeof invitation !== "string" || !validCode(invitation)) {
    return authRedirect(new URL("/auth/problem?reason=invitation", origin))
  }
  return beginPortal(origin, {
    invitation,
    register: form.get("mode") === "register",
    next: "/",
  })
}
