import "server-only"

import { api, download, type Me } from "./api"
import { getPortalMe } from "./portal"

export async function downloadQuotePDF(
  request: Request,
  id: string,
  portal: boolean
) {
  const me = portal ? await getPortalMe() : await api<Me>("/v1/me")
  if (!me) return new Response(null, { status: 404 })

  const prefix = portal ? "/v1/portal" : "/v1"
  const type = me.managed ? "external-quotes" : "quotes"
  const query = new URLSearchParams()
  const search = new URL(request.url).searchParams
  if (!me.managed) {
    for (const key of ["revision", "selection"]) {
      const value = search.get(key)
      if (value !== null) query.set(key, value)
    }
  }
  if (search.get("inline") === "1") {
    query.set("inline", "1")
  }
  const qs = query.toString()
  return download(
    `${prefix}/${type}/${encodeURIComponent(id)}/pdf${qs ? `?${qs}` : ""}`
  )
}
