/** Portale liegen unter `<slug>.<Basis>`, die Verwaltung unter der Basis selbst. */
export const baseHost = process.env.MANDUO_BASE_HOST ?? "localhost"

/** Slug des Portals oder `null` für die Verwaltung, `undefined` für fremde Hosts. */
export function portalSlug(host: string | null): string | null | undefined {
  const name = (host ?? "").replace(/:\d+$/, "").toLowerCase()
  if (name === baseHost) return null
  if (process.env.NODE_ENV !== "production" && name === "127.0.0.1") return null
  if (!name.endsWith(`.${baseHost}`)) return undefined
  const slug = name.slice(0, -baseHost.length - 1)
  return /^[a-z0-9][a-z0-9-]*$/.test(slug) ? slug : undefined
}

/** Adresse eines Portals mit dem Port der aktuellen Anfrage. */
export function portalUrl(slug: string, host: string | null) {
  const port = /:\d+$/.exec(host ?? "")?.[0] ?? ""
  const scheme = process.env.NODE_ENV === "production" ? "https" : "http"
  return `${scheme}://${slug}.${baseHost}${port}`
}
