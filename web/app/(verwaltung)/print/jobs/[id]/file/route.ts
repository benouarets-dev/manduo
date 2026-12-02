import { printJobDownload } from "@/lib/document-download"

export async function GET(
  _: Request,
  { params }: RouteContext<"/print/jobs/[id]/file">
) {
  return printJobDownload((await params).id, false)
}
