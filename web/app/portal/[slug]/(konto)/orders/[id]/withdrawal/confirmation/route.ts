import { download } from "@/lib/api"

export async function GET(
  _: Request,
  { params }: RouteContext<"/portal/[slug]/orders/[id]/withdrawal/confirmation">
) {
  const { id } = await params
  return download(
    `/v1/portal/orders/${encodeURIComponent(id)}/withdrawal/receipt`
  )
}
