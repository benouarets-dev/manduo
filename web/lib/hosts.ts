/** Portale liegen unter `<slug>.<Basis>`, die Verwaltung unter der Basis selbst. */
export const baseHost = process.env.MANDUO_BASE_HOST ?? "localhost"

/** Slug des Portals oder `null` für die Verwaltung, `undefined` für fremde Hosts. */
export function portalSlug(host: string | null): string | null | undefined {
  const name = (host ?? "").replace(/:\d+$/, "").toLowerCase()
  if (name === baseHost) return null
  // In der Entwicklung ist die Verwaltung auch über jede IP-Adresse des Rechners erreichbar
  // (WLAN, Ethernet, Hotspot, VPN).
  if (process.env.NODE_ENV !== "production" && isIPAddress(name)) return null
  if (!name.endsWith(`.${baseHost}`)) return undefined
  const slug = name.slice(0, -baseHost.length - 1)
  return /^[a-z0-9][a-z0-9-]*$/.test(slug) ? slug : undefined
}

function isIPAddress(name: string) {
  return /^\d{1,3}(\.\d{1,3}){3}$/.test(name) || /^\[[0-9a-f:.]+\]$/.test(name)
}

/** Adresse eines Portals mit dem Port der aktuellen Anfrage. */
export function portalUrl(slug: string, host: string | null) {
  const port = /:\d+$/.exec(host ?? "")?.[0] ?? ""
  const scheme = process.env.NODE_ENV === "production" ? "https" : "http"
  return `${scheme}://${slug}.${baseHost}${port}`
}
