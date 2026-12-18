import { strToU8, zipSync } from "fflate"

import { api, fetchFile, type Invoice } from "@/lib/api"

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/**
 * Mehrere Rechnungen als ein ZIP: `?kind=pdf` die PDFs, `?kind=einvoice` die
 * XRechnung-Dateien (nur in Manduo ausgestellte Rechnungen). Was fehlt, steht
 * in „Hinweise.txt“ im ZIP.
 */
export async function GET(request: Request) {
  const url = new URL(request.url)
  const kind = url.searchParams.get("kind") === "einvoice" ? "einvoice" : "pdf"
  const ids = (url.searchParams.get("ids") ?? "")
    .split(",")
    .filter((id) => uuid.test(id))
  if (ids.length === 0 || ids.length > 100) {
    return new Response("Bitte 1 bis 100 Rechnungen auswählen.", {
      status: 400,
    })
  }

  const files: Record<string, Uint8Array> = {}
  const notes: string[] = []
  const unique = (name: string) => {
    let candidate = name
    for (let n = 2; candidate in files; n++)
      candidate = name.replace(/(\.\w+)$/, ` (${n})$1`)
    return candidate
  }

  for (const id of ids) {
    const invoice = await api<Invoice>(
      `/v1/invoices/${encodeURIComponent(id)}`
    ).catch(() => null)
    if (!invoice) {
      notes.push(`${id}: nicht gefunden`)
      continue
    }
    const name = (invoice.number ?? `Entwurf ${id.slice(0, 8)}`).replace(
      /[\\/:*?"<>|]/g,
      "-"
    )
    if (kind === "einvoice") {
      if (invoice.issuer !== "manduo" || invoice.status === "draft") {
        notes.push(
          `${name}: keine E-Rechnung (${invoice.status === "draft" ? "Entwurf" : "nicht in Manduo ausgestellt"})`
        )
        continue
      }
      const file = await fetchFile(
        `/v1/invoices/${encodeURIComponent(id)}/xrechnung`
      )
      if (file) files[unique(`${name}.xml`)] = file.bytes
      else notes.push(`${name}: XRechnung nicht verfügbar`)
      continue
    }
    const file = await fetchFile(`/v1/invoices/${encodeURIComponent(id)}/pdf`)
    if (file) files[unique(`${name}.pdf`)] = file.bytes
    else notes.push(`${name}: PDF nicht verfügbar`)
  }

  if (notes.length > 0) files["Hinweise.txt"] = strToU8(notes.join("\n") + "\n")
  const zip = zipSync(files, { level: 0 })
  const filename = kind === "einvoice" ? "E-Rechnungen.zip" : "Rechnungen.zip"
  return new Response(zip.buffer as ArrayBuffer, {
    headers: {
      "Content-Type": "application/zip",
      "Content-Disposition": `attachment; filename="${filename}"`,
      "Cache-Control": "private, no-store",
    },
  })
}
