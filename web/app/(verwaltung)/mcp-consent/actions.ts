"use server"

import { redirect } from "next/navigation"

import { ApiError, api } from "@/lib/api"

export async function finishMcpConsent(request: string, approve: boolean) {
  let target: string
  try {
    const response = await api<{ redirect: string }>("/v1/mcp/oauth/consent", {
      method: "POST",
      body: { request, approve },
    })
    target = response.redirect
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    const params = new URLSearchParams({ request, error: error.problem.code })
    target = `/mcp-consent?${params}`
  }
  redirect(target)
}
