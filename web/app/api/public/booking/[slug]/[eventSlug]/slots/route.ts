import { NextResponse } from "next/server"

import { ApiError, publicApi } from "@/lib/api"

export async function GET(
  request: Request,
  { params }: RouteContext<"/api/public/booking/[slug]/[eventSlug]/slots">
) {
  const { slug, eventSlug } = await params
  const { searchParams } = new URL(request.url)
  const query = new URLSearchParams()
  for (const k of ["from", "to", "tz"] as const) {
    const v = searchParams.get(k)?.trim()
    if (v) query.set(k, v)
  }
  const suffix = query.size > 0 ? `?${query.toString()}` : ""
  try {
    const data = await publicApi(
      `/v1/public/booking/${encodeURIComponent(slug)}/${encodeURIComponent(eventSlug)}/slots${suffix}`
    )
    return NextResponse.json(data, {
      headers: { "Cache-Control": "no-store" },
    })
  } catch (error) {
    if (error instanceof ApiError) {
      return NextResponse.json(error.problem, { status: error.problem.status })
    }
    return NextResponse.json({ code: "upstream_error" }, { status: 502 })
  }
}
