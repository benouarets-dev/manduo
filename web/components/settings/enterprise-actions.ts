"use server"

import { api, type SCIMTokenResult } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

const ALL_PERMISSIONS = [
  "customers:read",
  "customers:write",
  "sales:read",
  "sales:write",
  "billing:read",
  "billing:write",
  "projects:read",
  "projects:write",
  "documents:read",
  "documents:write",
  "tickets:read",
  "tickets:write",
  "audit:export",
  "settings:manage",
] as const

export async function createCustomRole(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["name", "description", "baseRole"])
  const permissions = ALL_PERMISSIONS.filter(
    (perm) => form.get(`perm_${perm}`) === "on"
  )
  return submit(values, () =>
    api("/v1/roles", {
      method: "POST",
      body: {
        name: values.name,
        description: values.description,
        baseRole: values.baseRole || "readonly",
        permissions,
      },
    })
  )
}

export async function deleteCustomRole(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/roles/${encodeURIComponent(id)}`, { method: "DELETE" })
  )
}

export async function updateEnterpriseSSO(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "protocol",
    "idpName",
    "issuerUrl",
    "metadataUrl",
    "clientId",
    "clientSecret",
    "allowedDomains",
  ])
  const allowedDomains = values.allowedDomains
    .split(/[\s,;]+/)
    .map((d) => d.trim().toLowerCase())
    .filter(Boolean)
  return submit(values, () =>
    api("/v1/enterprise/sso", {
      method: "PUT",
      body: {
        protocol: values.protocol || "none",
        enforced: form.get("enforced") === "on",
        idpName: values.idpName,
        issuerUrl: values.issuerUrl,
        metadataUrl: values.metadataUrl,
        clientId: values.clientId,
        clientSecret: values.clientSecret,
        allowedDomains,
        scimEnabled: form.get("scimEnabled") === "on",
      },
    })
  )
}

export async function rotateSCIMToken(): Promise<FormState> {
  let token = ""
  const state = await submit({}, async () => {
    const res = await api<SCIMTokenResult>("/v1/enterprise/sso/scim-token", {
      method: "POST",
    })
    token = res.token
    return res
  })
  return state.ok ? { ...state, secret: token } : state
}

export async function createSSOGroupMapping(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["idpGroup", "targetRole", "customRoleId"])
  return submit(values, () =>
    api("/v1/enterprise/group-mappings", {
      method: "POST",
      body: {
        idpGroup: values.idpGroup,
        targetRole: values.targetRole || "readonly",
        customRoleId: values.customRoleId || null,
      },
    })
  )
}

export async function deleteSSOGroupMapping(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/enterprise/group-mappings/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}
