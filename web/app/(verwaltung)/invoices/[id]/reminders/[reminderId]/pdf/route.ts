import { download } from "@/lib/api"

export async function GET(
  _request: Request,
  { params }: RouteContext<"/invoices/[id]/reminders/[reminderId]/pdf">
) {
  const { id, reminderId } = await params
  return download(
    `/v1/invoices/${encodeURIComponent(id)}/reminders/${encodeURIComponent(reminderId)}/pdf`
  )
}
