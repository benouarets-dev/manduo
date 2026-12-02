import { brandArchiveDownload } from "@/lib/document-download"

export async function GET(
  _: Request,
  { params }: RouteContext<"/brand-kit/[id]/archive">
) {
  const { id } = await params
  return brandArchiveDownload(id)
}
