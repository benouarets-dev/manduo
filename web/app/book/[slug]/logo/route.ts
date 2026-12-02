import { required } from "@/lib/auth/env"

export async function GET(
  _request: Request,
  { params }: RouteContext<"/book/[slug]/logo">
) {
  const { slug } = await params
  const base = process.env.MANDUO_PUBLIC_API_URL || required("MANDUO_API_URL")
  const target = new URL(
    `/v1/public/booking/logo/${encodeURIComponent(slug)}`,
    base
  )
  const res = await fetch(target, { cache: "no-store" })
  if (!res.ok) return new Response("Nicht gefunden", { status: 404 })
  return new Response(res.body, {
    headers: {
      "Content-Type": res.headers.get("Content-Type") || "image/png",
      "Cache-Control": "public, max-age=300, stale-while-revalidate=600",
      // Das Logo kann ein SVG eines Mandanten sein und läuft auf dem App-Origin: nie als Skript.
      "X-Content-Type-Options": "nosniff",
      "Content-Security-Policy":
        "sandbox; default-src 'none'; style-src 'unsafe-inline'",
    },
  })
}
