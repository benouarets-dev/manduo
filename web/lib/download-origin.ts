import { baseHost } from "./hosts"

export const downloadPath = "/file"
export const downloadTokenPattern = /^[A-Za-z0-9_-]{1,4096}$/

export function downloadOrigin() {
  const value = process.env.MANDUO_DOWNLOAD_ORIGIN
  if (!value) return null
  const url = new URL(value)
  const local =
    process.env.NODE_ENV === "development" &&
    baseHost === "localhost" &&
    url.hostname === "cdn.localhost"
  const appHost =
    url.hostname === baseHost ||
    url.hostname.endsWith(`.${baseHost}`) ||
    baseHost.endsWith(`.${url.hostname}`)
  if (
    url.username ||
    url.password ||
    url.pathname !== "/" ||
    url.search ||
    url.hash ||
    (appHost && !local) ||
    (url.protocol !== "https:" && !(local && url.protocol === "http:"))
  ) {
    throw new Error("MANDUO_DOWNLOAD_ORIGIN must be a separate HTTPS origin")
  }
  return url
}
