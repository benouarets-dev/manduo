import { NextResponse } from "next/server"

import { ApiError, api, type AnalyticsReplayDetail } from "@/lib/api"

export async function GET(
  _request: Request,
  { params }: RouteContext<"/websites/[site]/replays/[replayId]">
) {
  const { site: siteId, replayId } = await params
  try {
    const replay = await api<AnalyticsReplayDetail>(
      `/v1/analytics/sites/${encodeURIComponent(siteId)}/replays/${encodeURIComponent(replayId)}`
    )
    return NextResponse.json(replay)
  } catch (error) {
    if (error instanceof ApiError) {
      return NextResponse.json(error.problem, { status: error.problem.status })
    }
    return NextResponse.json(
      { code: "upstream_error", title: "Replay konnte nicht geladen werden" },
      { status: 500 }
    )
  }
}
