import { download } from "@/lib/api"

export async function GET(
  request: Request,
  { params }: RouteContext<"/invoices/[id]/pdf">
) {
  const { id } = await params
  const inline = new URL(request.url).searchParams.get("inline") === "1"
  return download(
    `/v1/invoices/${encodeURIComponent(id)}/pdf${inline ? "?inline=1" : ""}`
  )
}
