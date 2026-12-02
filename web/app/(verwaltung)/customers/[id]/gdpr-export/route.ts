import { download } from "@/lib/api"

export async function GET(
  _request: Request,
  { params }: RouteContext<"/customers/[id]/gdpr-export">
) {
  const { id } = await params
  return download(`/v1/customers/${encodeURIComponent(id)}/gdpr-export`)
}
