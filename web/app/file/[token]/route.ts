import { redeemDocument } from "@/lib/api"
import { downloadOrigin, downloadTokenPattern } from "@/lib/download-origin"

export async function GET(
  request: Request,
  { params }: RouteContext<"/file/[token]">
) {
  const origin = downloadOrigin()
  if (!origin || request.headers.get("host")?.toLowerCase() !== origin.host) {
    return new Response(null, { status: 404 })
  }
  const { token } = await params
  const response = downloadTokenPattern.test(token)
    ? await redeemDocument(token)
    : new Response(null, { status: 404 })
  response.headers.set("Cache-Control", "private, no-store")
  response.headers.set("Referrer-Policy", "no-referrer")
  // Signed URLs are the only credential. Anonymous font loads can follow the redirect.
  response.headers.set("Access-Control-Allow-Origin", "*")
  response.headers.set("Cross-Origin-Resource-Policy", "cross-origin")
  return response
}
