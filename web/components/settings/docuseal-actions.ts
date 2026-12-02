"use server"

import {
  api,
  type DocuSealConfig,
  type DocuSealMigrationResult,
  type DocuSealTestResult,
  type SignatureSettings,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function configureDocuSeal(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "baseUrl",
    "apiKey",
    "webhookSecret",
    "signatureLevel",
  ])
  let secret = ""
  const state = await submit(values, async () => {
    const res = await api<{
      config: DocuSealConfig
      webhookSecret?: string
    }>("/v1/integrations/docuseal", {
      method: "PUT",
      body: {
        baseUrl: values.baseUrl,
        apiKey: values.apiKey,
        webhookSecret: values.webhookSecret,
        signatureLevel: values.signatureLevel || "ses",
      },
    })
    secret = res.webhookSecret ?? ""
    return res
  })
  return state.ok && secret ? { ...state, secret } : state
}

export async function testDocuSeal(): Promise<FormState> {
  return submit({}, async () => {
    const res = await api<DocuSealTestResult>(
      "/v1/integrations/docuseal/test",
      {
        method: "POST",
      }
    )
    if (!res.ok) {
      throw new Error(res.error || "DocuSeal-Verbindungstest fehlgeschlagen.")
    }
    return res
  })
}

export async function migrateDocuSealToManduo(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["baseUrl", "apiKey", "customerId"])
  const disconnectAfter = form.get("disconnectAfter") === "on"
  return submit(
    {
      baseUrl: values.baseUrl ?? "",
      customerId: values.customerId ?? "",
    },
    () =>
      api<DocuSealMigrationResult>("/v1/integrations/docuseal/migrate", {
        method: "POST",
        body: {
          baseUrl: values.baseUrl,
          apiKey: values.apiKey,
          customerId: values.customerId ? values.customerId : null,
          disconnectAfter,
        },
      })
  )
}

export async function disconnectDocuSeal(): Promise<FormState> {
  return submit({}, () =>
    api("/v1/integrations/docuseal", { method: "DELETE" })
  )
}

export async function saveSignatureSettings(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "defaultLevel",
    "preferredProvider",
    "retentionYears",
    "defaultMessage",
  ])
  const requireIdentityCheckForAes =
    form.get("requireIdentityCheckForAes") === "on"
  return submit(values, () =>
    api<SignatureSettings>("/v1/signature-settings", {
      method: "PUT",
      body: {
        defaultLevel: values.defaultLevel || "ses",
        preferredProvider: values.preferredProvider || "manduo",
        retentionYears: Number(values.retentionYears || 8),
        defaultMessage: values.defaultMessage,
        requireIdentityCheckForAes,
      },
    })
  )
}
