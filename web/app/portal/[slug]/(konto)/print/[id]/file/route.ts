import { printJobDownload } from "@/lib/document-download"

export async function GET(
  _: Request,
  { params }: RouteContext<"/portal/[slug]/print/[id]/file">
) {
  return printJobDownload((await params).id, true)
}
