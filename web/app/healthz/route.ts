/** Bereitschaft für opngw (Runner und Gateway prüfen über die interne Adresse, ohne Host). */
export function GET() {
  return new Response("ok", { headers: { "cache-control": "no-store" } })
}
