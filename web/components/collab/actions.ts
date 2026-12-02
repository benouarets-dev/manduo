"use server"

import { allowed } from "@/lib/allowed"
import { revalidatePath } from "next/cache"
import { headers } from "next/headers"
import { redirect } from "next/navigation"

import {
  api,
  ApiError,
  apiMultipart,
  upload,
  type BrandKit,
  type Contact,
  type CustomerPage,
  type Document,
  type DocumentInput,
  type SignatureField,
  type Ticket,
  type VersionPage,
} from "@/lib/api"
import type { FormState } from "@/lib/form"
import { portalSlug } from "@/lib/hosts"
import { idempotency, read, submit } from "@/lib/submit"

/** Verwaltung und Portal nutzen dieselben Vorgänge; der Host entscheidet über den Weg. */
async function base() {
  return portalSlug((await headers()).get("host")) ? "/v1/portal" : "/v1"
}

function file(form: FormData): File | null {
  const value = form.get("file")
  return value instanceof File && value.size > 0 ? value : null
}

function files(form: FormData): File[] {
  return form
    .getAll("file")
    .filter((value): value is File => value instanceof File && value.size > 0)
}

const id = encodeURIComponent

const documentFields = [
  "customerId",
  "projectId",
  "ticketId",
  "name",
  "folder",
  "visibility",
  "retention",
]

function documentInput(values: Record<string, string>, form: FormData) {
  const { customerId, projectId, ticketId, retention, ...rest } = values
  const signable = form.get("signable") === "on"
  const normalizedCustomerId = customerId?.trim() || null
  return {
    ...rest,
    customerId: normalizedCustomerId,
    projectId: normalizedCustomerId ? projectId || null : null,
    ticketId: normalizedCustomerId ? ticketId || null : null,
    retention: Number(retention ?? 0),
    signable,
    ...(signable || !normalizedCustomerId ? { visibility: "internal" } : {}),
  }
}

const missing: FormState = {
  error: "Bitte prüfe die markierten Felder.",
  errors: { file: "Bitte eine Datei auswählen." },
}

export async function uploadDocument(_: FormState, form: FormData) {
  const values = read(form, documentFields)
  const content = file(form)
  if (!content) return { ...missing, values }
  return submit(values, async () => {
    const res = await upload<Document>(
      `${await base()}/documents`,
      documentInput(values, form),
      content
    )
    revalidatePath("/documents")
    if (res.customerId) revalidatePath(`/customers/${res.customerId}`)
    return res
  })
}

const contractFields = [
  "customerId",
  "name",
  "folder",
  "visibility",
  "retention",
  "title",
  "subtitle",
  "contractNumber",
  "contractDate",
  "effectiveDate",
  "validUntil",
  "place",
  "partiesIntro",
  "body",
  "providerRoleLabel",
  "providerSignerName",
  "customerRoleLabel",
  "customerSignerName",
]

function contractPayload(values: Record<string, string>, form: FormData) {
  const normalizedCustomerId = values.customerId?.trim() || null
  const signable =
    form.get("signable") === "true" || form.get("signable") === "on"
  const showSignatureBlock = form.get("showSignatureBlock") !== "false"
  const showFoldMarks = form.get("showFoldMarks") === "true"
  const footerStyle =
    form.get("footerStyle") === "stationery" ? "stationery" : "compact"
  const isTemplate = form.get("isTemplate") === "true"
  let variables: {
    key: string
    label: string
    value: string
    fillBy: "sender" | "signer"
  }[] = []
  try {
    const parsed = JSON.parse(String(form.get("variablesJson") || "[]"))
    if (Array.isArray(parsed)) {
      variables = parsed.map((v) => ({
        key: String(v?.key ?? "").trim(),
        label: String(v?.label ?? "").trim(),
        value: String(v?.value ?? ""),
        fillBy: v?.fillBy === "signer" ? "signer" : "sender",
      }))
    }
  } catch {
    variables = []
  }
  return {
    customerId: normalizedCustomerId,
    projectId: null,
    ticketId: null,
    name: values.name?.trim() || values.title?.trim() || "",
    folder: values.folder?.trim() ?? "",
    visibility:
      signable || !normalizedCustomerId
        ? "internal"
        : values.visibility || "internal",
    retention: Number(values.retention ?? 0),
    signable: normalizedCustomerId ? signable : false,
    kind: "contract",
    title: values.title?.trim() ?? "",
    subtitle: values.subtitle?.trim() ?? "",
    contractNumber: values.contractNumber?.trim() ?? "",
    contractDate: values.contractDate?.trim() ?? "",
    effectiveDate: values.effectiveDate?.trim() ?? "",
    validUntil: values.validUntil?.trim() ?? "",
    place: values.place?.trim() ?? "",
    partiesIntro: values.partiesIntro?.trim() ?? "",
    body: values.body ?? "",
    showSignatureBlock,
    providerRoleLabel: values.providerRoleLabel?.trim() || "Anbieter",
    providerSignerName: values.providerSignerName?.trim() ?? "",
    customerRoleLabel: values.customerRoleLabel?.trim() || "Kunde",
    customerSignerName: values.customerSignerName?.trim() ?? "",
    showFoldMarks,
    footerStyle,
    isTemplate,
    variables,
  }
}

/**
 * Erzeugt aus einem Mustervertrag einen Vertrag für einen Kunden und startet auf Wunsch
 * direkt die Signaturanfrage an den Kunden.
 */
export async function createContractFromTemplate(
  templateId: string,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "customerId",
    "name",
    "contractNumber",
    "contractDate",
    "effectiveDate",
    "validUntil",
    "signerName",
    "signerEmail",
    "message",
  ])
  const send = form.get("send") === "on" || form.get("send") === "true"
  const fieldValues: Record<string, string> = {}
  for (const [key, value] of form) {
    if (key.startsWith("value.") && typeof value === "string") {
      fieldValues[key.slice(6)] = value
    }
  }
  if (send && (!values.signerName?.trim() || !values.signerEmail?.trim())) {
    return {
      values,
      errors: {
        ...(values.signerName?.trim() ? {} : { signerName: "Name angeben." }),
        ...(values.signerEmail?.trim()
          ? {}
          : { signerEmail: "E-Mail-Adresse angeben." }),
      },
    }
  }
  let createdId = ""
  let sendError = ""
  const res = await submit(values, async () => {
    const doc = await api<Document>(
      `/v1/documents/${id(templateId)}/contract-from-template`,
      {
        method: "POST",
        body: {
          customerId: values.customerId,
          name: values.name?.trim() ?? "",
          contractNumber: values.contractNumber?.trim() ?? "",
          contractDate: values.contractDate ?? "",
          effectiveDate: values.effectiveDate ?? "",
          validUntil: values.validUntil ?? "",
          values: fieldValues,
        },
      }
    )
    createdId = doc.id
    if (send) {
      // Der Vertrag bleibt auch bestehen, wenn die Signaturanfrage scheitert.
      await api(`/v1/documents/${id(doc.id)}/docuseal-submissions`, {
        method: "POST",
        body: {
          provider: "",
          version: 0,
          title: "",
          message: values.message ?? "",
          sendEmail: true,
          signers: [
            {
              name: values.signerName?.trim() ?? "",
              email: values.signerEmail?.trim() ?? "",
              role: doc.sourceData?.customerRoleLabel || "Kunde",
            },
          ],
        },
      }).catch((e: unknown) => {
        sendError = e instanceof Error ? e.message : "Unbekannter Fehler"
      })
    }
    revalidatePath("/documents")
    return doc
  })
  if (createdId && sendError) {
    return {
      values,
      error: `Der Vertrag wurde erstellt, die Signaturanfrage aber nicht gestartet (${sendError}). Starte sie auf der Vertragsseite.`,
    }
  }
  if (createdId) redirect(`/documents/${createdId}`)
  return res
}

export async function composeContract(_: FormState, form: FormData) {
  const values = read(form, contractFields)
  return submit(values, async () => {
    const res = await api<Document>("/v1/documents/compose", {
      method: "POST",
      body: contractPayload(values, form),
    })
    revalidatePath("/documents")
    return res
  })
}

export async function updateComposedContract(
  documentId: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, contractFields)
  return submit(values, async () => {
    const res = await api<Document>(`/v1/documents/${id(documentId)}/compose`, {
      method: "PUT",
      body: contractPayload(values, form),
    })
    revalidatePath("/documents")
    revalidatePath(`/documents/${documentId}`)
    return res
  })
}

export async function createDocumentFolder(_: FormState, form: FormData) {
  const values = read(form, ["parentPath", "name"])
  const name = (values.name ?? "").trim()
  const parent = (values.parentPath ?? "").trim().replace(/^\/+|\/+$/g, "")
  const fullPath = parent ? `${parent}/${name}` : name
  return submit(values, async () => {
    const res = await api("/v1/document-folders", {
      method: "POST",
      body: { path: fullPath },
    })
    revalidatePath("/documents")
    return res
  })
}

export async function deleteDocumentFolder(folderId: string) {
  return submit({}, async () => {
    const res = await api(`/v1/document-folders/${id(folderId)}`, {
      method: "DELETE",
    })
    revalidatePath("/documents")
    return res
  })
}

export async function setDocumentAccess(
  document: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["visibility"])
  return submit(values, () =>
    api(`/v1/documents/${id(document)}/access`, {
      method: "PUT",
      body: {
        visibility: values.visibility,
        contactIds:
          values.visibility === "contacts" ? form.getAll("contactIds") : [],
      },
    })
  )
}

export async function uploadVersion(
  document: string,
  _: FormState,
  form: FormData
) {
  const content = file(form)
  if (!content) return missing
  return submit({}, async () => {
    const res = await upload<Document>(
      `${await base()}/documents/${id(document)}/versions`,
      {},
      content
    )
    revalidatePath("/documents")
    revalidatePath(`/documents/${document}`)
    return res
  })
}

/** Versionen eines Dokuments für den Verlauf im Zeilenmenü. */
export async function listVersions(document: string, page: number) {
  if (!Number.isInteger(page) || page < 1 || page > 100_000) return null
  try {
    return await api<VersionPage>(
      `${await base()}/documents/${id(document)}/versions?limit=10&page=${page}`
    )
  } catch (error) {
    if (error instanceof ApiError) return null
    throw error
  }
}

export async function updateDocument(
  document: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, documentFields)
  return submit(values, async () => {
    const res = await api<Document>(`/v1/documents/${id(document)}`, {
      method: "PUT",
      body: documentInput(values, form) as DocumentInput,
    })
    revalidatePath("/documents")
    revalidatePath(`/documents/${document}`)
    return res
  })
}

export async function saveSignatureFields(
  documentId: string,
  fields: SignatureField[]
): Promise<FormState> {
  return submit({}, async () => {
    await api<Document>(`/v1/documents/${id(documentId)}/signature-fields`, {
      method: "PUT",
      body: { fields },
    })
    revalidatePath(`/documents/${documentId}`)
  })
}

export async function changeState(
  kind: "documents" | "tickets" | "projects",
  item: string,
  action: "archive" | "restore"
) {
  kind = allowed(kind, ["documents", "tickets", "projects"])
  action = allowed(action, ["archive", "restore"])
  return submit({}, () =>
    api(`/v1/${kind}/${id(item)}/${action}`, { method: "POST" })
  )
}

export async function deleteItem(
  kind: "documents" | "tickets" | "projects" | "customers",
  item: string,
  /** Von der Seite des Gelöschten zur Liste. */
  then: "/tickets" | "/projects" | "/customers" | null
) {
  kind = allowed(kind, ["documents", "tickets", "projects", "customers"])
  then =
    then === null
      ? null
      : allowed(then, ["/tickets", "/projects", "/customers"])
  const result = await submit({}, () =>
    api(`/v1/${kind}/${id(item)}`, { method: "DELETE" })
  )
  if (result.ok && then) redirect(then)
  return result
}

export async function createTicket(_: FormState, form: FormData) {
  const values = read(form, [
    "customerId",
    "projectId",
    "type",
    "subject",
    "priority",
    "body",
  ])
  const { customerId, projectId, ...rest } = values
  return submit(values, async () =>
    api<Ticket>(`${await base()}/tickets`, {
      method: "POST",
      body: {
        ...rest,
        ...(customerId && { customerId }),
        projectId: projectId || null,
      },
      headers: idempotency(form),
    })
  )
}

async function replyTo(
  scope: "tickets" | "projects",
  item: string,
  form: FormData
) {
  const values = read(form, ["body"])
  const contents = files(form)
  const message = { body: values.body, internal: form.get("internal") === "on" }
  const requestHeaders = idempotency(form)
  return submit(values, async () => {
    const path = `${await base()}/${scope}/${id(item)}/messages`
    if (contents.length === 0) {
      return api(path, {
        method: "POST",
        body: message,
        headers: requestHeaders,
      })
    }
    const upload = new FormData()
    upload.set("message", JSON.stringify(message))
    for (const content of contents) upload.append("file", content)
    return apiMultipart(path, upload, requestHeaders)
  })
}

export async function reply(ticket: string, _: FormState, form: FormData) {
  return replyTo("tickets", ticket, form)
}

export async function updateTicket(
  ticket: string,
  version: number,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["status", "priority", "assigneeId"])
  return submit(values, () =>
    api<Ticket>(`/v1/tickets/${id(ticket)}`, {
      method: "PUT",
      body: { ...values, assigneeId: values.assigneeId || null },
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function setTicketStatus(
  ticket: string,
  version: number,
  status: Ticket["status"],
  priority: Ticket["priority"],
  assigneeId: string | null
) {
  return submit({}, () =>
    api<Ticket>(`/v1/tickets/${id(ticket)}`, {
      method: "PUT",
      body: { status, priority, assigneeId },
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function replyProject(
  project: string,
  _: FormState,
  form: FormData
) {
  return replyTo("projects", project, form)
}

export async function markConversationRead(
  scope: "ticket" | "project",
  scopeId: string,
  lastReadMessageId: string
) {
  const prefix = await base()
  try {
    await api(`${prefix}/conversations/${scope}/${id(scopeId)}/read`, {
      method: "POST",
      body: { lastReadMessageId },
    })
  } catch {
    // Lesestatus ist nicht blockierend.
  }
}

export async function closeTicket(ticket: string) {
  return submit({}, async () =>
    api<Ticket>(`${await base()}/tickets/${id(ticket)}/close`, {
      method: "POST",
    })
  )
}

export async function searchBrandKitCandidates(search: string, page: number) {
  if (
    typeof search !== "string" ||
    !Number.isInteger(page) ||
    page < 1 ||
    page > 100_000
  )
    return null
  const query = new URLSearchParams({
    brandKit: "false",
    limit: "25",
    page: String(page),
    search: search.trim(),
  })
  try {
    const { items, total } = await api<CustomerPage>(`/v1/customers?${query}`)
    return {
      total,
      items: items.map(({ id, displayName, number }) => ({
        id,
        displayName,
        number,
      })),
    }
  } catch (error) {
    if (error instanceof ApiError) return null
    throw error
  }
}

export async function enableBrandKit(_: FormState, form: FormData) {
  const values = read(form, ["customerId"])
  if (!values.customerId) {
    return {
      error: "Bitte wähle einen Kunden aus.",
      errors: { customerId: "Bitte wähle einen Kunden aus." },
      values,
    }
  }
  const customerId = id(values.customerId)
  const result = await submit(values, () =>
    api<BrandKit>(`/v1/customers/${customerId}/brand-kit`, { method: "PUT" })
  )
  if (result.ok) {
    revalidatePath("/documents/brand-kit")
    revalidatePath("/portal/[slug]", "layout")
    redirect(`/documents/brand-kit/${customerId}`)
  }
  return result
}

/** Ohne Kunde handelt der Auftraggeber im Portal. */
export async function addBrandItem(
  customer: string | null,
  kind: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, [
    "name",
    "variant",
    "hex",
    "cmyk",
    "pantone",
    "weights",
    "source",
    "background",
    "notes",
  ])
  const { name, variant, ...data } = values
  const path = customer
    ? `/v1/customers/${id(customer)}/brand-kit`
    : "/v1/portal/brand-kit"
  return submit(values, () =>
    upload<BrandKit>(
      path,
      { kind, variant: variant ?? "", name, data },
      file(form)
    )
  )
}

export async function deleteBrandItem(item: string) {
  return submit({}, async () =>
    api<BrandKit>(`${await base()}/brand-items/${id(item)}`, {
      method: "DELETE",
    })
  )
}

/** Unterzeichnende Person eines Kunden: Freigabeberechtigte zuerst, dann der erste Kontakt mit E-Mail. */
export async function contractSignerSuggestion(
  customerId: string
): Promise<{ name: string; email: string } | null> {
  if (!customerId) return null
  const page = await api<{ items: Contact[] }>(
    `/v1/customers/${id(customerId)}/contacts?limit=50&page=1`
  ).catch(() => null)
  const withEmail = (page?.items ?? []).filter((c) => c.email)
  const pick =
    withEmail.find((c) => c.approver || c.role === "admin") ?? withEmail[0]
  return pick
    ? {
        name: `${pick.firstName} ${pick.lastName}`.trim(),
        email: pick.email ?? "",
      }
    : null
}
