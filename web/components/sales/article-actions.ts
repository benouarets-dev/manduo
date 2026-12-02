"use server"

import { revalidatePath } from "next/cache"

import { api, type ArticleInput, type ArticleUnitVariant } from "@/lib/api"
import type { FormState } from "@/lib/form"
import { parseDecimal } from "@/lib/money"
import { idempotency, read, submit } from "@/lib/submit"

const path = (id: string) => `/v1/articles/${encodeURIComponent(id)}`

type RawVariant = {
  unit?: string
  label?: string
  multiplier?: string
}

async function save(
  form: FormData,
  send: (body: ArticleInput) => Promise<unknown>
): Promise<FormState> {
  const values = read(form, [
    "number",
    "name",
    "description",
    "unit",
    "priceCents",
    "purchasePriceCents",
    "taxRate",
    "categoryId",
    "unitVariants",
  ])
  const priceCents = parseDecimal(values.priceCents ?? "", 2)
  if (priceCents === null) {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors: {
        priceCents: "Gib den Nettopreis mit Komma an, zum Beispiel 85,00.",
      },
      values,
    }
  }
  const purchaseRaw = (values.purchasePriceCents ?? "").trim()
  const purchasePriceCents =
    purchaseRaw === "" ? 0 : (parseDecimal(purchaseRaw, 2) ?? -1)
  if (purchasePriceCents < 0) {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors: {
        purchasePriceCents:
          "Gib den Einkaufspreis mit Komma an, zum Beispiel 0,00.",
      },
      values,
    }
  }

  const unitVariants: ArticleUnitVariant[] = []
  if (values.unitVariants) {
    let raw: RawVariant[]
    try {
      raw = JSON.parse(values.unitVariants) as RawVariant[]
    } catch {
      return {
        error: "Bitte prüfe die weiteren Einheiten.",
        errors: { unitVariants: "Ungültige Einheiten-Daten." },
        values,
      }
    }
    if (Array.isArray(raw)) {
      for (let i = 0; i < raw.length; i++) {
        const row = raw[i]
        const unit = (row.unit ?? "").trim()
        const label = (row.label ?? "").trim()
        const multStr = (row.multiplier ?? "").trim()
        if (!unit && !multStr && !label) continue
        const multiplierMilli = parseDecimal(multStr, 3)
        if (!unit) {
          return {
            error: "Bitte prüfe die weiteren Einheiten.",
            errors: {
              unitVariants: `Weitere Einheit ${i + 1}: Bitte eine Einheit angeben (z. B. Tag, Psch, Stk).`,
            },
            values,
          }
        }
        if (multiplierMilli === null || multiplierMilli <= 0) {
          return {
            error: "Bitte prüfe die weiteren Einheiten.",
            errors: {
              unitVariants: `Weitere Einheit ${i + 1}: Bitte einen positiven Faktor angeben (z. B. 8 oder 0,5).`,
            },
            values,
          }
        }
        unitVariants.push({
          unit,
          label: label || undefined,
          multiplierMilli,
        })
      }
    }
  }

  return submit(values, () =>
    send({
      number: values.number ?? "",
      name: values.name ?? "",
      description: values.description ?? "",
      unit: values.unit ?? "",
      priceCents,
      purchasePriceCents,
      taxRate: Number(values.taxRate) as ArticleInput["taxRate"],
      categoryId: values.categoryId ? values.categoryId : null,
      unitVariants,
    })
  )
}

export async function createArticle(_: FormState, form: FormData) {
  return save(form, (body) =>
    api("/v1/articles", { method: "POST", body, headers: idempotency(form) })
  )
}

export async function updateArticle(
  id: string,
  version: number,
  _: FormState,
  form: FormData
) {
  return save(form, (body) =>
    api(path(id), {
      method: "PUT",
      body,
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function archiveArticle(
  id: string,
  version: number,
  archived: boolean
) {
  return submit({}, () =>
    api(`${path(id)}/${archived ? "archive" : "restore"}`, {
      method: "POST",
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function createArticleCategory(_: FormState, form: FormData) {
  const values = read(form, ["name", "description"])
  return submit(values, () =>
    api("/v1/article-categories", {
      method: "POST",
      body: {
        name: values.name ?? "",
        description: values.description ?? "",
      },
    })
  )
}

export async function updateArticleCategory(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["name", "description"])
  return submit(values, () =>
    api(`/v1/article-categories/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: {
        name: values.name ?? "",
        description: values.description ?? "",
      },
    })
  )
}

export async function deleteArticleCategory(id: string) {
  return submit({}, () =>
    api(`/v1/article-categories/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
  )
}

export async function createWarehouse(_: FormState, form: FormData) {
  const values = read(form, ["name", "code", "location", "description"])
  return submit(values, async () => {
    const res = await api("/v1/warehouses", {
      method: "POST",
      body: {
        name: values.name ?? "",
        code: values.code ?? "",
        location: values.location ?? "",
        description: values.description ?? "",
        isDefault: form.get("isDefault") === "on",
      },
    })
    revalidatePath("/articles")
    revalidatePath("/inventory")
    return res
  })
}

export async function updateWarehouse(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["name", "code", "location", "description"])
  return submit(values, async () => {
    const res = await api(`/v1/warehouses/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: {
        name: values.name ?? "",
        code: values.code ?? "",
        location: values.location ?? "",
        description: values.description ?? "",
        isDefault: form.get("isDefault") === "on",
      },
    })
    revalidatePath("/articles")
    revalidatePath("/inventory")
    return res
  })
}

export async function deleteWarehouse(id: string) {
  return submit({}, async () => {
    const res = await api(`/v1/warehouses/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidatePath("/articles")
    revalidatePath("/inventory")
    return res
  })
}

export async function recordInventoryMovement(_: FormState, form: FormData) {
  const values = read(form, [
    "articleId",
    "warehouseId",
    "targetWarehouseId",
    "kind",
    "quantity",
    "reference",
    "note",
  ])
  const kind = values.kind || "in"
  const rawQty = (values.quantity ?? "").trim()
  const isNeg = rawQty.startsWith("-")
  const absQty = parseDecimal(isNeg ? rawQty.slice(1) : rawQty, 3)
  if (absQty === null || absQty === 0 || (isNeg && kind !== "adjustment")) {
    return {
      error: "Bitte prüfe die Menge.",
      errors: {
        quantity:
          kind === "adjustment"
            ? "Gib eine positive oder negative Korrekturmenge an (z. B. 5 oder -2)."
            : "Gib eine positive Menge an (z. B. 10 oder 2,5).",
      },
      values,
    }
  }
  const quantityMilli = isNeg ? -absQty : absQty
  return submit(values, async () => {
    const res = await api("/v1/inventory/movements", {
      method: "POST",
      body: {
        articleId: values.articleId,
        warehouseId: values.warehouseId,
        targetWarehouseId:
          kind === "transfer" ? values.targetWarehouseId || null : null,
        kind,
        quantityMilli,
        reference: values.reference ?? "",
        note: values.note ?? "",
      },
    })
    revalidatePath("/articles")
    revalidatePath("/inventory")
    return res
  })
}
