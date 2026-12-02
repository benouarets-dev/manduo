import { brandArchiveDownload } from "@/lib/document-download"

export async function GET() {
  return brandArchiveDownload()
}
