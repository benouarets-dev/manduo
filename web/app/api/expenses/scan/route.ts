import { NextResponse } from "next/server"

import { ApiError, apiMultipart, type ReceiptScanResult } from "@/lib/api"
import { oidcEnabled, requestOrigin } from "@/lib/auth/env"

export async function POST(request: Request) {
  // Wie bei den Auth-Routen: nur vom eigenen Origin (Schutz vor CSRF über Portal-Subdomains).
  if (oidcEnabled()) {
    const origin = requestOrigin(request.headers.get("host"))
    if (!origin || request.headers.get("origin") !== origin) {
      return new NextResponse(null, { status: 403 })
    }
  }
  try {
    const incoming = await request.formData()
    const file = incoming.get("file")
    if (!(file instanceof File) || file.size === 0) {
      return NextResponse.json(
        { code: "file_required", title: "Keine Datei ausgewählt." },
        { status: 400 }
      )
    }
    const forward = new FormData()
    forward.set("file", file, file.name)
    const result = await apiMultipart<ReceiptScanResult>(
      "/v1/expenses/scan",
      forward,
      {},
      "POST"
    )
    return NextResponse.json(result)
  } catch (error) {
    if (error instanceof ApiError) {
      return NextResponse.json(error.problem, { status: error.problem.status })
    }
    return NextResponse.json(
      { code: "scan_failed", title: "Beleg konnte nicht analysiert werden." },
      { status: 500 }
    )
  }
}
