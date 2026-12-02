import { required } from "@/lib/auth/env"

export async function GET(
  _request: Request,
  { params }: RouteContext<"/book/appointment/[token]/ics">
) {
  const { token } = await params
  const base = process.env.MANDUO_PUBLIC_API_URL || required("MANDUO_API_URL")
  const target = new URL(
    `/v1/public/booking/manage/${encodeURIComponent(token)}/ics`,
    base
  )
  const res = await fetch(target, { cache: "no-store" })
  if (!res.ok) return new Response("Nicht gefunden", { status: 404 })
  const headers = new Headers({
    "Content-Type": "text/calendar; charset=utf-8",
    "Cache-Control": "private, no-store",
  })
  const cd = res.headers.get("Content-Disposition")
  if (cd) headers.set("Content-Disposition", cd)
  return new Response(res.body, { headers })
}
