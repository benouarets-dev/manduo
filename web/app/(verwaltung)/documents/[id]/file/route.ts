import { documentDownload } from "@/lib/document-download"

export async function GET(
  request: Request,
  { params }: RouteContext<"/documents/[id]/file">
) {
  return documentDownload(request, (await params).id, false)
}
