import { apiStream } from "@/lib/api"

export const dynamic = "force-dynamic"

/** Reicht den Ereignisstrom der Glocke durch: "changed" bei jeder neuen Benachrichtigung. */
export async function GET(request: Request) {
  const upstream = await apiStream("/v1/notifications/events", request.signal)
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
