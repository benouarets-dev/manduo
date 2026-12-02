import "server-only"

import { NextResponse } from "next/server"

import { api, ApiError, download, type DocumentFileLink } from "./api"
import {
  downloadOrigin,
  downloadPath,
  downloadTokenPattern,
} from "./download-origin"

export async function documentDownload(
  request: Request,
  id: string,
  portal: boolean
) {
  const search = new URL(request.url).searchParams
  const query = new URLSearchParams()
  if (search.has("inline")) query.set("inline", "1")
  const version = search.get("version")
  if (version !== null) query.set("version", version)
  const path = `/v1${portal ? "/portal" : ""}/documents/${encodeURIComponent(id)}`
  return redirectDownload(`${path}/file-link?${query}`, `${path}/file?${query}`)
}

/** PDF eines Druckauftrags, nur über die Download-Domain. */
export function printJobDownload(id: string, portal: boolean) {
  const path = `/v1${portal ? "/portal" : ""}/print/jobs/${encodeURIComponent(id)}`
  return redirectDownload(`${path}/file-link`, `${path}/file`)
}

/** Druckdatei (Trennseite mit Packliste, danach der Brief) für die Verwaltung. */
export function printJobPrintDownload(id: string) {
  const path = `/v1/print/jobs/${encodeURIComponent(id)}`
  return redirectDownload(`${path}/print-file-link`, `${path}/print-file`)
}

/** Sammeldruck: je Auftrag Trennseite und Brief in einer Datei. */
export function printBatchDownload(ids: string[]) {
  const query = new URLSearchParams()
  for (const id of ids) query.append("id", id)
  return redirectDownload(
    `/v1/print/batch-file-link?${query}`,
    `/v1/print/batch-file?${query}`
  )
}

export function brandArchiveDownload(customer?: string) {
  const path = customer
    ? `/v1/customers/${encodeURIComponent(customer)}/brand-kit/archive`
    : "/v1/portal/brand-kit/archive"
  return redirectDownload(`${path}-link`, path)
}

async function redirectDownload(linkPath: string, fallback: string) {
  const origin = downloadOrigin()

  if (!origin) {
    if (process.env.NODE_ENV === "production") {
      return new Response(null, {
        status: 503,
        headers: { "Cache-Control": "no-store" },
      })
    }
    return download(fallback)
  }
  try {
    const { token } = await api<DocumentFileLink>(linkPath)
    if (!downloadTokenPattern.test(token))
      return new Response(null, { status: 502 })
    const target = new URL(`${downloadPath}/${token}`, origin)
    const response = NextResponse.redirect(target, 303)
    response.headers.set("Cache-Control", "private, no-store")
    response.headers.set("Referrer-Policy", "no-referrer")
    return response
  } catch (error) {
    if (error instanceof ApiError && error.problem.status < 500) {
      return new Response(null, {
        status: 404,
        headers: { "Cache-Control": "no-store" },
      })
    }
    throw error
  }
}
