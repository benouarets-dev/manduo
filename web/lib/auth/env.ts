import { baseHost, portalSlug } from "@/lib/hosts"

export const oidcEnabled = () => process.env.MANDUO_AUTH === "opngw"
export const devEnabled = () =>
  process.env.NODE_ENV === "development" && process.env.MANDUO_AUTH === "dev"

export function required(name: string): string {
  const value = process.env[name]
  if (!value) throw new Error(`${name} is not set`)
  return value
}

export const env = {
  get issuer() {
    const url = new URL(required("OIDC_ISSUER"))
    if (
      url.protocol !== "https:" &&
      (process.env.MANDUO_ENV !== "development" ||
        url.protocol !== "http:" ||
        !["localhost", "127.0.0.1", "[::1]"].includes(url.hostname))
    ) {
      throw new Error("OIDC_ISSUER requires HTTPS or local development")
    }
    return url
  },
  get clientId() {
    return required("OIDC_CLIENT_ID")
  },
  get clientSecret() {
    return required("OIDC_CLIENT_SECRET")
  },
  get origin() {
    const url = new URL(required("APP_ORIGIN"))
    if (
      url.hostname !== baseHost ||
      url.username ||
      url.password ||
      url.pathname !== "/" ||
      url.search ||
      url.hash ||
      (url.protocol !== "https:" &&
        !(
          url.protocol === "http:" &&
          baseHost === "localhost" &&
          process.env.MANDUO_ENV === "development"
        ))
    ) {
      throw new Error("APP_ORIGIN does not match the configured Manduo host")
    }
    return url.origin
  },
  get sessionKey() {
    const key = Buffer.from(required("SESSION_SECRET"), "base64")
    if (key.length !== 32)
      throw new Error("SESSION_SECRET must be 32 bytes in base64")
    return key
  },
}

/** Keine Weiterleitung aus Forwarded-Headern oder frei wählbaren Ziel-URLs. */
export function requestOrigin(host: string | null) {
  const slug = portalSlug(host)
  if (slug === undefined) return null
  const root = new URL(env.origin)
  if (slug !== null) root.hostname = `${slug}.${baseHost}`
  return root.host === host?.toLowerCase() ? root.origin : null
}

export function localPath(value: string | null) {
  if (
    !value ||
    value.length > 2048 ||
    !value.startsWith("/") ||
    value.startsWith("//") ||
    /[\\\x00-\x20\x7f]/.test(value)
  )
    return "/"
  const target = new URL(value, env.origin)
  return target.origin === env.origin &&
    !/^\/(auth|portal)(\/|$)/.test(target.pathname)
    ? target.pathname + target.search
    : "/"
}
