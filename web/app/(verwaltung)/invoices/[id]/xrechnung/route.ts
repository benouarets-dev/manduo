import { apiStream } from "@/lib/api"

export async function GET(
  request: Request,
  context: { params: Promise<{ id: string }> }
) {
  const { id } = await context.params
  const upstream = await apiStream(
    `/v1/invoices/${encodeURIComponent(id)}/xrechnung`,
    request.signal
  )
  if (!upstream.ok || !upstream.body) {
    return new Response(null, { status: upstream.status })
  }
  return new Response(upstream.body, {
    status: 200,
    headers: {
      "Content-Type":
        upstream.headers.get("Content-Type") ??
        "application/xml; charset=utf-8",
      "Content-Disposition":
        upstream.headers.get("Content-Disposition") ??
        `attachment; filename="xrechnung.xml"`,
      "Cache-Control": "no-store",
    },
  })
}
