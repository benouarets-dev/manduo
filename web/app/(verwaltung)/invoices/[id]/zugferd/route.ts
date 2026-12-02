import { download } from "@/lib/api"

export async function GET(
  request: Request,
  { params }: RouteContext<"/invoices/[id]/zugferd">
) {
  const { id } = await params
  const inline = new URL(request.url).searchParams.get("inline") === "1"
  return download(
    `/v1/invoices/${encodeURIComponent(id)}/zugferd${inline ? "?inline=1" : ""}`
  )
}
