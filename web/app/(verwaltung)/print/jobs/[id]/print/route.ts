import { printJobPrintDownload } from "@/lib/document-download"

export async function GET(
  _: Request,
  { params }: RouteContext<"/print/jobs/[id]/print">
) {
  return printJobPrintDownload((await params).id)
}
