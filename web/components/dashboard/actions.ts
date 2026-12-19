"use server"

import { revalidatePath } from "next/cache"

import {
  api,
  apiMultipart,
  type DunningCandidate,
  type Expense,
  type ExpenseDunning,
  type ExpenseInput,
  type Schemas,
} from "@/lib/api"

type DunningInput = Schemas["DunningInput"]
import type { FormState } from "@/lib/form"
import { submit } from "@/lib/submit"

function revalidateFinance() {
  revalidatePath("/overview")
  revalidatePath("/expenses")
  revalidatePath("/payments")
}

export async function saveExpenseStudio(
  form: FormData
): Promise<{ ok: true; expense: Expense } | { ok: false; error: string }> {
  const rawPayload = form.get("payload")
  if (typeof rawPayload !== "string") {
    return { ok: false, error: "Ungültige Formulardaten." }
  }
  let parsed: { id?: string; input: ExpenseInput }
  try {
    parsed = JSON.parse(rawPayload) as { id?: string; input: ExpenseInput }
  } catch {
    return { ok: false, error: "Ungültiges JSON-Format." }
  }

  let savedExpense: Expense | null = null
  const res = await submit({}, async () => {
    const saved = parsed.id
      ? await api<Expense>(`/v1/expenses/${encodeURIComponent(parsed.id)}`, {
          method: "PUT",
          body: parsed.input,
        })
      : await api<Expense>("/v1/expenses", {
          method: "POST",
          body: parsed.input,
        })

    const file = form.get("file")
    let finalExpense = saved
    if (file instanceof File && file.size > 0) {
      const fd = new FormData()
      fd.set("file", file, file.name)
      finalExpense = await apiMultipart<Expense>(
        `/v1/expenses/${encodeURIComponent(saved.id)}/receipt`,
        fd,
        {},
        "PUT"
      )
    }
    savedExpense = finalExpense
    revalidateFinance()
  })

  if (res.error || !savedExpense) {
    return { ok: false, error: res.error || "Fehler beim Speichern." }
  }
  return { ok: true, expense: savedExpense }
}

export async function deleteExpense(id: string): Promise<FormState> {
  return submit({}, async () => {
    const res = await api(`/v1/expenses/${encodeURIComponent(id)}`, {
      method: "DELETE",
    })
    revalidateFinance()
    return res
  })
}

/** Ausgaben, zu denen eine hochgeladene Mahnung gehören könnte. */
export async function findDunningCandidates(query: {
  reference: string
  vendor: string
  amountCents: number
  feeCents: number
}): Promise<DunningCandidate[]> {
  const params = new URLSearchParams({
    reference: query.reference,
    vendor: query.vendor,
    amountCents: String(query.amountCents),
    feeCents: String(query.feeCents),
  })
  try {
    const res = await api<{ items: DunningCandidate[] }>(
      `/v1/expenses/dunning-candidates?${params}`
    )
    return res.items
  } catch {
    return []
  }
}

/**
 * Ordnet eine eingegangene Mahnung einer Ausgabe zu: neue Frist, Gebühr als eigene Ausgabe und
 * die Datei der Mahnung.
 */
export async function recordExpenseDunning(
  expenseId: string,
  form: FormData
): Promise<{ ok: true } | { ok: false; error: string }> {
  const rawPayload = form.get("payload")
  if (typeof rawPayload !== "string") {
    return { ok: false, error: "Ungültige Formulardaten." }
  }
  const res = await submit({}, async () => {
    const dunning = await api<ExpenseDunning>(
      `/v1/expenses/${encodeURIComponent(expenseId)}/dunnings`,
      { method: "POST", body: JSON.parse(rawPayload) as DunningInput }
    )
    const file = form.get("file")
    if (file instanceof File && file.size > 0) {
      const fd = new FormData()
      fd.set("file", file, file.name)
      await apiMultipart(
        `/v1/expenses/${encodeURIComponent(expenseId)}/dunnings/${encodeURIComponent(dunning.id)}/file`,
        fd,
        {},
        "PUT"
      )
    }
    revalidateFinance()
  })
  return res.error ? { ok: false, error: res.error } : { ok: true }
}

export async function listExpenseDunnings(
  expenseId: string
): Promise<ExpenseDunning[]> {
  try {
    const res = await api<{ items: ExpenseDunning[] }>(
      `/v1/expenses/${encodeURIComponent(expenseId)}/dunnings`
    )
    return res.items
  } catch {
    return []
  }
}

export async function deleteExpenseDunning(
  expenseId: string,
  dunningId: string
): Promise<FormState> {
  return submit({}, async () => {
    await api(
      `/v1/expenses/${encodeURIComponent(expenseId)}/dunnings/${encodeURIComponent(dunningId)}`,
      { method: "DELETE" }
    )
    revalidateFinance()
  })
}

export async function getExpense(id: string): Promise<Expense | null> {
  try {
    return await api<Expense>(`/v1/expenses/${encodeURIComponent(id)}`)
  } catch {
    return null
  }
}
