import { download } from "@/lib/api"

/**
 * Bytes des aktuellen PDFs für den Dokumenten-Builder (pdf.js liest sie per fetch). Als Anhang mit
 * Sandbox-CSP ausgeliefert, im Browser geöffnet also nie als Seite der App.
 */
export async function GET(
  _request: Request,
  { params }: RouteContext<"/documents/[id]/pdf">
) {
  const { id } = await params
  return download(`/v1/documents/${encodeURIComponent(id)}/file`)
}
