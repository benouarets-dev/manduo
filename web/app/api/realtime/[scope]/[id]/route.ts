import { headers } from "next/headers"

import { apiStream } from "@/lib/api"
import { portalSlug } from "@/lib/hosts"

export const dynamic = "force-dynamic"

export async function GET(
  request: Request,
  context: { params: Promise<{ scope: string; id: string }> }
) {
  const { scope, id } = await context.params
  if (scope !== "ticket" && scope !== "project") {
    return new Response("Invalid scope", { status: 400 })
  }
  const prefix = portalSlug((await headers()).get("host"))
    ? "/v1/portal"
    : "/v1"
  const upstream = await apiStream(
    `${prefix}/conversations/${scope}/${encodeURIComponent(id)}/events`,
    request.signal
  )
  if (!upstream.ok || !upstream.body) {
    return new Response(null, { status: upstream.status })
  }
  return new Response(upstream.body, {
    status: 200,
    headers: {
      "Content-Type": "text/event-stream",
      "Cache-Control": "no-store, no-transform",
      Connection: "keep-alive",
      "X-Accel-Buffering": "no",
    },
  })
}
