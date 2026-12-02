import { downloadQuotePDF } from "@/lib/quote-pdf"

export async function GET(
  request: Request,
  { params }: RouteContext<"/portal/[slug]/quotes/[id]/pdf">
) {
  return downloadQuotePDF(request, (await params).id, true)
}
