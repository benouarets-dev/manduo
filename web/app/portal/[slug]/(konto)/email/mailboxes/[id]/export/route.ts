import { downloadMailboxExport } from "@/lib/api"

export async function GET(
  request: Request,
  { params }: RouteContext<"/portal/[slug]/email/mailboxes/[id]/export">
) {
  const { id } = await params
  return downloadMailboxExport(id, request.signal)
}
