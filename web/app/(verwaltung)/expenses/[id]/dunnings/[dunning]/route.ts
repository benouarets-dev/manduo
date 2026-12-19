import { download } from "@/lib/api"

export async function GET(
  request: Request,
  { params }: { params: Promise<{ id: string; dunning: string }> }
) {
  const { id, dunning } = await params
  const url = new URL(request.url)
  const dl = url.searchParams.get("download") === "1" ? "?download=1" : ""
  return download(
    `/v1/expenses/${encodeURIComponent(id)}/dunnings/${encodeURIComponent(dunning)}/file${dl}`
  )
}
