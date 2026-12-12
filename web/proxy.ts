import { NextResponse, type NextRequest } from "next/server"

import { oidcEnabled, requestOrigin } from "@/lib/auth/env"
import { sessionCookie, validCode } from "@/lib/auth/session"
import { downloadOrigin, downloadPath } from "@/lib/download-origin"
import { portalSlug } from "@/lib/hosts"

/** Trennt Verwaltung und Portale anhand des Hosts. */
export function proxy(request: NextRequest) {
  const host = request.headers.get("host")?.toLowerCase()
  const { pathname } = request.nextUrl
  const files = downloadOrigin()
  const isFile = pathname.startsWith(`${downloadPath}/`)
  if (files && files.host === host) {
    return isFile
      ? NextResponse.next()
      : new NextResponse(null, { status: 404 })
  }
  if (isFile) return new NextResponse(null, { status: 404 })
  const slug = portalSlug(host ?? null)
  if (slug === undefined || /^\/portal(\/|$)/.test(pathname)) {
    return new NextResponse("Nicht gefunden", { status: 404 })
  }
  if (oidcEnabled()) {
    const origin = requestOrigin(request.headers.get("host"))
    if (!origin) return new NextResponse(null, { status: 404 })
    if (
      /^\/(auth|status|help|legal|register|book|api\/public)(\/|$)/.test(
        pathname
      )
    ) {
      return NextResponse.next()
    }
    if (
      slug === null &&
      pathname !== "/" &&
      request.method === "GET" &&
      !validCode(request.cookies.get(sessionCookie())?.value)
    ) {
      const login = new URL("/auth/login", origin)
      login.searchParams.set("next", pathname + request.nextUrl.search)
      return NextResponse.redirect(login)
    }
  } else if (/^\/help(\/|$)/.test(pathname)) {
    return NextResponse.next()
  }
  if (slug === null || pathname.startsWith("/api/")) return NextResponse.next()
  // The local Next.js rewrites route portal hosts behind the dev gateway.
  if (process.env.OPNGW_DEV_PORT) return NextResponse.next()
  const url = request.nextUrl.clone()
  url.pathname = `/portal/${slug}${pathname === "/" ? "" : pathname}`
  return NextResponse.rewrite(url)
}

// Öffentliche Marken-Assets aus /public dürfen ohne Anmeldung und ohne Portal-Rewrite geladen werden,
// /healthz ohne Host-Prüfung (Bereitschaft für opngw). Umzugsarchive sind größer als der Puffer
// des Proxys (proxyClientMaxBodySize); ihre Route prüft Host und Anmeldung selbst.
export const config = {
  matcher:
    "/((?!_next/|favicon.ico|healthz$|manduo_[a-z_]+\\.png$|settings/tenant-transfer$).*)",
}
