import { download } from "@/lib/api"

export async function GET(request: Request) {
  const { searchParams } = new URL(request.url)
  const query = new URLSearchParams()
  const from = searchParams.get("from")?.trim()
  const to = searchParams.get("to")?.trim()
  if (from) query.set("from", from)
  if (to) query.set("to", to)
  const suffix = query.size > 0 ? `?${query.toString()}` : ""
  return download(`/v1/gobd/export${suffix}`)
}
