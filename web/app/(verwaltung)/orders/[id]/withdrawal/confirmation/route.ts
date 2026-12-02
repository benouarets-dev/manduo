import { download } from "@/lib/api"

export async function GET(
  _: Request,
  { params }: RouteContext<"/orders/[id]/withdrawal/confirmation">
) {
  const { id } = await params
  return download(`/v1/orders/${encodeURIComponent(id)}/withdrawal/receipt`)
}
