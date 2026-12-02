import { download } from "@/lib/api"

export async function GET(request: Request) {
  const src = new URL(request.url).searchParams
  const query = new URLSearchParams()
  for (const key of ["from", "to", "chart", "consultant", "client"]) {
    const val = src.get(key)
    if (val) query.set(key, val)
  }
  const qs = query.toString()
  return download(`/v1/exports/datev${qs ? `?${qs}` : ""}`)
}
