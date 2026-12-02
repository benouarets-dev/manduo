import { NextResponse } from "next/server"

import { ApiError, publicApi } from "@/lib/api"

export async function POST(
  request: Request,
  { params }: RouteContext<"/api/public/booking/[slug]/[eventSlug]/book">
) {
  const { slug, eventSlug } = await params
  const body = await request.json().catch(() => null)
  if (!body) {
    return NextResponse.json({ code: "invalid_json" }, { status: 400 })
  }
  try {
    const data = await publicApi(
      `/v1/public/booking/${encodeURIComponent(slug)}/${encodeURIComponent(eventSlug)}/book`,
      { method: "POST", body }
    )
    return NextResponse.json(data, { status: 201 })
  } catch (error) {
    if (error instanceof ApiError) {
      return NextResponse.json(error.problem, { status: error.problem.status })
    }
    return NextResponse.json({ code: "upstream_error" }, { status: 502 })
  }
}
