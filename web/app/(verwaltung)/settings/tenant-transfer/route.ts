import { headers } from "next/headers"

import {
  ApiError,
  downloadTenantTransfer,
  importTenantTransfer,
} from "@/lib/api"
import { downloadOrigin } from "@/lib/download-origin"
import { portalSlug } from "@/lib/hosts"

// Archive sind oft größer als das Puffer-Limit von proxy.ts; die Route steht deshalb nicht im
// Matcher und prüft die Anmeldung selbst über die API.
/** Nur auf dem Host der Verwaltung, nicht in Portalen oder auf dem Download-Origin. */
async function staffHost() {
  const host = (await headers()).get("host")?.toLowerCase() ?? null
  return portalSlug(host) === null && downloadOrigin()?.host !== host
}

export async function GET() {
  if (!(await staffHost())) return new Response(null, { status: 404 })
  return downloadTenantTransfer()
}

export async function POST(request: Request) {
  if (!(await staffHost())) return new Response(null, { status: 404 })
  if (!request.body) {
    return Response.json({ code: "body_unreadable" }, { status: 400 })
  }
  try {
    return Response.json(await importTenantTransfer(request.body))
  } catch (error) {
    if (error instanceof ApiError) {
      return Response.json(
        { code: error.problem.code },
        { status: error.problem.status }
      )
    }
    throw error
  }
}
