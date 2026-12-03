import { download } from "@/lib/api"

/** Monatsauswertung des Briefversands als CSV. */
export async function GET(request: Request) {
  const month = new URL(request.url).searchParams.get("month") ?? ""
  if (!/^\d{4}-\d{2}$/.test(month)) {
    return new Response("Ungültiger Monat", { status: 400 })
  }
  return download(`/v1/print/reports?format=csv&month=${month}`)
}
