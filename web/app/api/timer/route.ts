import { api, ApiError, type Timer, type TimerSnapshot } from "@/lib/api"
import { portalSlug } from "@/lib/hosts"

export async function GET(request: Request) {
  if (portalSlug(request.headers.get("host")) !== null) {
    return new Response(null, { status: 404 })
  }
  try {
    const timer = await api<Timer>("/v1/timer")
    return Response.json(
      { ...timer, serverNow: Date.now() } satisfies TimerSnapshot,
      { headers: { "Cache-Control": "no-store" } }
    )
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    return new Response(null, { status: error.problem.status })
  }
}
