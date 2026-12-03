"use server"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function saveAnalyticsSite(
  siteId: string | null,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "name",
    "domain",
    "replaySampleRate",
    "bannerTitle",
    "bannerDescription",
    "privacyUrl",
    "acceptAllLabel",
    "rejectAllLabel",
    "saveLabel",
    "position",
  ])
  const sampleRate = Number.parseInt(values.replaySampleRate || "25", 10)
  return submit(values, () =>
    api(
      siteId
        ? `/v1/analytics/sites/${encodeURIComponent(siteId)}`
        : "/v1/analytics/sites",
      {
        method: siteId ? "PUT" : "POST",
        body: {
          name: values.name,
          domain: values.domain,
          cookielessDefault: form.get("cookielessDefault") === "on",
          respectDnt: form.get("respectDnt") === "on",
          replayEnabled: form.get("replayEnabled") === "on",
          replaySampleRate: Number.isFinite(sampleRate) ? sampleRate : 25,
          replayMaskInputs: form.get("replayMaskInputs") === "on",
          bannerEnabled: form.get("bannerEnabled") === "on",
          bannerConfig: {
            title: values.bannerTitle || undefined,
            description: values.bannerDescription || undefined,
            privacyUrl: values.privacyUrl || undefined,
            acceptAllLabel: values.acceptAllLabel || undefined,
            rejectAllLabel: values.rejectAllLabel || undefined,
            saveLabel: values.saveLabel || undefined,
            position: values.position || "bottom-right",
          },
        },
      }
    )
  )
}

export async function deleteAnalyticsSite(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/analytics/sites/${encodeURIComponent(id)}`, { method: "DELETE" })
  )
}

export async function createAnalyticsFunnel(
  siteId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["name", "stepsText"])
  const steps = values.stepsText
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const parts = line.split("|").map((s) => s.trim())
      if (parts.length >= 3) {
        return {
          label: parts[0],
          matchType: parts[1].toLowerCase() === "event" ? "event" : "path",
          matchValue: parts[2],
        }
      }
      const val = parts[1] ?? parts[0]
      return {
        label: parts[0] || val,
        matchType: val.startsWith("/") ? "path" : "event",
        matchValue: val,
      }
    })
  return submit(values, () =>
    api(`/v1/analytics/sites/${encodeURIComponent(siteId)}/funnels`, {
      method: "POST",
      body: { name: values.name, steps },
    })
  )
}

export async function deleteAnalyticsFunnel(
  siteId: string,
  funnelId: string
): Promise<FormState> {
  return submit({}, () =>
    api(
      `/v1/analytics/sites/${encodeURIComponent(siteId)}/funnels/${encodeURIComponent(funnelId)}`,
      { method: "DELETE" }
    )
  )
}

/** Überwachung und Wochenbericht einer Website speichern. */
export async function saveWebsiteMonitor(
  siteId: string,
  input: { enabled: boolean; weeklyReport: boolean; reportRecipients: string[] }
): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/analytics/sites/${encodeURIComponent(siteId)}/monitor`, {
      method: "PUT",
      body: input,
    })
  )
}
