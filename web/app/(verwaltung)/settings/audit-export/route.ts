import { download } from "@/lib/api"

export async function GET(request: Request) {
  const { searchParams } = new URL(request.url)
  const query = new URLSearchParams()
  for (const key of ["format", "from", "to", "action"] as const) {
    const val = searchParams.get(key)?.trim()
    if (val) query.set(key, val)
  }
  const suffix = query.size > 0 ? `?${query.toString()}` : ""
  return download(`/v1/audit/export${suffix}`)
}
