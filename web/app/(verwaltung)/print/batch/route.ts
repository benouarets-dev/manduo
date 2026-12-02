import { printBatchDownload } from "@/lib/document-download"

export async function GET(request: Request) {
  const ids = new URL(request.url).searchParams.getAll("id")
  return printBatchDownload(ids)
}
