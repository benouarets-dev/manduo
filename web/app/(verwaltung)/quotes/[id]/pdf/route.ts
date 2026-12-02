import { downloadQuotePDF } from "@/lib/quote-pdf"

export async function GET(
  request: Request,
  { params }: RouteContext<"/quotes/[id]/pdf">
) {
  return downloadQuotePDF(request, (await params).id, false)
}
