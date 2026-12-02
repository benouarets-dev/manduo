import { download } from "@/lib/api"

export async function GET(
  _request: Request,
  { params }: RouteContext<"/bookings/[id]/ics">
) {
  const { id } = await params
  return download(`/v1/bookings/${encodeURIComponent(id)}/ics`)
}
