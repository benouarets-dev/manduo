import { download } from "@/lib/api"

export async function GET(
  _request: Request,
  { params }: RouteContext<"/websites/[site]/consents">
) {
  const { site: siteId } = await params
  return download(
    `/v1/analytics/sites/${encodeURIComponent(siteId)}/consents/export`
  )
}
