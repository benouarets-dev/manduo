"use server"

import { api } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { read, submit } from "@/lib/submit"

export async function saveCMSCollection(
  collectionId: string | null,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "slug",
    "name",
    "singularName",
    "description",
    "fieldsJson",
  ])
  let fields: unknown[] = []
  try {
    const parsed = JSON.parse(values.fieldsJson || "[]")
    if (Array.isArray(parsed)) fields = parsed
  } catch {
    return { error: "Ungültige Felddefinitionen.", values }
  }
  return submit(values, () =>
    api(
      collectionId
        ? `/v1/cms/collections/${encodeURIComponent(collectionId)}`
        : "/v1/cms/collections",
      {
        method: collectionId ? "PUT" : "POST",
        body: {
          slug: values.slug,
          name: values.name,
          singularName: values.singularName,
          description: values.description,
          hasRss: form.get("hasRss") === "on",
          fields,
        },
      }
    )
  )
}

export async function deleteCMSCollection(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/cms/collections/${encodeURIComponent(id)}`, { method: "DELETE" })
  )
}

export async function saveCMSEntry(
  entryId: string | null,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, [
    "collectionId",
    "slug",
    "title",
    "excerpt",
    "body",
    "fieldsJson",
    "authorName",
    "category",
    "tags",
    "coverImageUrl",
    "seoTitle",
    "seoDescription",
    "status",
    "publishedAt",
  ])
  let fields: Record<string, unknown> = {}
  if (values.fieldsJson) {
    try {
      const parsed = JSON.parse(values.fieldsJson)
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
        fields = parsed as Record<string, unknown>
      }
    } catch {
      return { error: "Ungültige benutzerdefinierte Felder.", values }
    }
  }
  const tags = values.tags
    .split(",")
    .map((t) => t.trim())
    .filter(Boolean)
  return submit(values, () =>
    api(
      entryId
        ? `/v1/cms/entries/${encodeURIComponent(entryId)}`
        : "/v1/cms/entries",
      {
        method: entryId ? "PUT" : "POST",
        body: {
          collectionId: values.collectionId,
          slug: values.slug,
          title: values.title,
          excerpt: values.excerpt,
          body: values.body,
          fields,
          authorName: values.authorName,
          category: values.category,
          tags,
          coverImageUrl: values.coverImageUrl,
          seoTitle: values.seoTitle,
          seoDescription: values.seoDescription,
          status: values.status || "draft",
          publishedAt: values.publishedAt || null,
        },
      }
    )
  )
}

export async function deleteCMSEntry(id: string): Promise<FormState> {
  return submit({}, () =>
    api(`/v1/cms/entries/${encodeURIComponent(id)}`, { method: "DELETE" })
  )
}

export async function restoreCMSEntryRevision(
  entryId: string,
  revision: number
): Promise<FormState> {
  return submit({}, () =>
    api(
      `/v1/cms/entries/${encodeURIComponent(entryId)}/revisions/${revision}/restore`,
      { method: "POST" }
    )
  )
}

export async function saveCMSMenu(
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["slug", "name", "itemsText"])
  const items = values.itemsText
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const [label, href] = line.split("|").map((s) => s.trim())
      return {
        label: label || href || "Link",
        href: href || "/",
        external: Boolean(href?.startsWith("http")),
      }
    })
  return submit(values, () =>
    api("/v1/cms/menus", {
      method: "PUT",
      body: {
        slug: values.slug,
        name: values.name,
        items,
      },
    })
  )
}
