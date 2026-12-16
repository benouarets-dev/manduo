import { apiStream } from "@/lib/api"

export const dynamic = "force-dynamic"

/** Reicht den Live-Strom eines Assistenten-Auftrags durch (`data: <AssistantDetail>`). */
export async function GET(
  request: Request,
  { params }: RouteContext<"/api/assistant/sessions/[id]/events">
) {
  const { id } = await params
  const since = new URL(request.url).searchParams.get("since") ?? "0"
  const query = new URLSearchParams({
    since: /^\d+$/.test(since) ? since : "0",
  })
  const upstream = await apiStream(
    `/v1/assistant/sessions/${encodeURIComponent(id)}/events?${query}`,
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
