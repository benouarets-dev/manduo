"use server"

import { cookies } from "next/headers"
import { redirect } from "next/navigation"

import { api, sandboxCookie } from "@/lib/api"
import { submit } from "@/lib/submit"

/** Wechselt die Verwaltung zwischen echten Daten und Testbereich. */
export async function setSandbox(on: boolean) {
  const jar = await cookies()
  if (on) {
    jar.set(sandboxCookie, "1", { httpOnly: true, sameSite: "lax", path: "/" })
  } else {
    jar.delete(sandboxCookie)
  }
  // Detailseiten gehören zum jeweils anderen Bereich.
  redirect("/overview")
}

export async function resetSandbox() {
  return submit({}, () => api("/v1/sandbox/reset", { method: "POST" }))
}
