import { NextResponse } from "next/server"

export function authRedirect(url: URL | string) {
  const response = NextResponse.redirect(url, 303)
  response.headers.set("Cache-Control", "no-store")
  response.headers.set("Referrer-Policy", "no-referrer")
  return response
}

export const authError = (
  origin: string,
  code: "sign-in" | "invitation" | "unavailable"
) => authRedirect(new URL(`/auth/problem?reason=${code}`, origin))
